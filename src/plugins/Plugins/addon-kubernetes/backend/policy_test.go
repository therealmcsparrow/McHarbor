// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// --- fixtures ---------------------------------------------------------------

func boolp(b bool) *bool { return &b }

func compliantPod(ns, name string) corev1.Pod {
	return corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
		Spec: corev1.PodSpec{
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot:   boolp(true),
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			},
			Containers: []corev1.Container{{
				Name: "app", Image: "nginx",
				SecurityContext: &corev1.SecurityContext{
					AllowPrivilegeEscalation: boolp(false),
					Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
				},
			}},
		},
	}
}

func privilegedPod(ns, name string) corev1.Pod {
	return corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
		Spec: corev1.PodSpec{
			Volumes:    []corev1.Volume{{Name: "root", VolumeSource: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/"}}}},
			Containers: []corev1.Container{{Name: "app", Image: "busybox", SecurityContext: &corev1.SecurityContext{Privileged: boolp(true)}}},
		},
	}
}

// plainPod meets baseline but not restricted.
func plainPod(ns, name string) corev1.Pod {
	return corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "nginx"}}},
	}
}

// fakePolicyCluster is an in-memory API server for the policy calls.
type fakePolicyCluster struct {
	minor      int
	ns         map[string]*corev1.Namespace
	podList    []corev1.Pod
	netpols    map[string]networkingv1.NetworkPolicy
	dsList     []appsv1.DaemonSet
	patches    []string
	dryRuns    int
	applied    []string
	deleted    []string
	forbidPods bool
	warnings   []string
	// truncatePods makes the pod list report that it hit its bound.
	truncatePods bool
	// failApply and failPatch make that call fail; failPatch counts down real patches.
	failApply map[string]error
	failPatch int
	// nextRV is the resourceVersion a written network policy gets.
	nextRV int
}

func newFakePolicyCluster(namespaces ...string) *fakePolicyCluster {
	f := &fakePolicyCluster{minor: 30, ns: map[string]*corev1.Namespace{}, netpols: map[string]networkingv1.NetworkPolicy{}}
	for _, n := range namespaces {
		f.ns[n] = &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: n, ResourceVersion: "1", Labels: map[string]string{corev1.LabelMetadataName: n}}}
	}
	return f
}

func (f *fakePolicyCluster) serverMinor(context.Context) (int, error) { return f.minor, nil }

func (f *fakePolicyCluster) namespaces(context.Context, int64) ([]corev1.Namespace, bool, error) {
	out := []corev1.Namespace{}
	for _, n := range f.ns {
		out = append(out, *n.DeepCopy())
	}
	return out, false, nil
}

func (f *fakePolicyCluster) namespace(_ context.Context, name string) (*corev1.Namespace, error) {
	n, ok := f.ns[name]
	if !ok {
		return nil, apierrors.NewNotFound(schema.GroupResource{Resource: "namespaces"}, name)
	}
	return n.DeepCopy(), nil
}

func (f *fakePolicyCluster) pods(_ context.Context, namespace string, _ int64) ([]corev1.Pod, bool, error) {
	if f.forbidPods {
		return nil, false, policyCallError(apierrors.NewForbidden(schema.GroupResource{Resource: "pods"}, "", nil), "list", "pods")
	}
	out := []corev1.Pod{}
	for _, p := range f.podList {
		if namespace == "" || p.Namespace == namespace {
			out = append(out, p)
		}
	}
	return out, f.truncatePods, nil
}

func (f *fakePolicyCluster) networkPolicies(_ context.Context, namespace, selector string) ([]networkingv1.NetworkPolicy, error) {
	out := []networkingv1.NetworkPolicy{}
	for _, p := range f.netpols {
		if namespace != "" && p.Namespace != namespace {
			continue
		}
		if selector == managedSelector && p.Labels[labelManagedBy] != labelManagedByMe {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

func (f *fakePolicyCluster) daemonSets(context.Context, string) ([]appsv1.DaemonSet, error) {
	return f.dsList, nil
}

func (f *fakePolicyCluster) patchNamespace(_ context.Context, name string, body []byte, dryRun bool) ([]string, error) {
	n, ok := f.ns[name]
	if !ok {
		return nil, apierrors.NewNotFound(schema.GroupResource{Resource: "namespaces"}, name)
	}
	var p labelPatch
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	if p.Metadata.ResourceVersion != n.ResourceVersion {
		return nil, apierrors.NewConflict(schema.GroupResource{Resource: "namespaces"}, name, nil)
	}
	if dryRun {
		f.dryRuns++
		return f.warnings, nil
	}
	if f.failPatch > 0 {
		f.failPatch--
		return nil, errors.New("injected namespace patch failure")
	}
	f.patches = append(f.patches, string(body))
	for k, v := range p.Metadata.Labels {
		if v == nil {
			delete(n.Labels, k)
		} else {
			n.Labels[k] = *v
		}
	}
	rv, _ := strconv.Atoi(n.ResourceVersion)
	n.ResourceVersion = strconv.Itoa(rv + 1)
	return nil, nil
}

func (f *fakePolicyCluster) applyNetworkPolicy(_ context.Context, namespace, name string, body []byte, dryRun bool) ([]string, error) {
	if dryRun {
		f.dryRuns++
		return f.warnings, nil
	}
	if err := f.failApply[name]; err != nil {
		return nil, err
	}
	var np networkingv1.NetworkPolicy
	if err := json.Unmarshal(body, &np); err != nil {
		return nil, err
	}
	np.Namespace = namespace
	f.nextRV++
	np.ResourceVersion = strconv.Itoa(f.nextRV)
	f.netpols[namespace+"/"+name] = np
	f.applied = append(f.applied, name)
	return nil, nil
}

func (f *fakePolicyCluster) deleteNetworkPolicy(_ context.Context, namespace, name string) error {
	delete(f.netpols, namespace+"/"+name)
	f.deleted = append(f.deleted, name)
	return nil
}

// failingDB fails every statement containing match, and passes the rest to the real store.
type failingDB struct {
	pluginDB
	match string
}

func (f *failingDB) Exec(ctx context.Context, query string, args ...any) (int64, error) {
	if f.match != "" && strings.Contains(query, f.match) {
		return 0, errors.New("injected store failure")
	}
	return f.pluginDB.Exec(ctx, query, args...)
}

// denyReq is a default-deny pack request with the acknowledgement and typed namespace it needs.
func denyReq(ns, pack string) PolicyRequest {
	return PolicyRequest{Namespace: ns, Pack: pack, AcknowledgeViolations: true, ConfirmNamespace: ns}
}

// preview returns the preview the handler serves for req.
func (h *policyHarness) preview(t *testing.T, req PolicyRequest) PolicyPreview {
	t.Helper()
	_, env := h.call(t, http.MethodPost, "/policies/preview", req)
	raw, _ := json.Marshal(env.Data)
	var p PolicyPreview
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// apply previews req, then applies it carrying that preview's token, as the dialog does.
func (h *policyHarness) apply(t *testing.T, req PolicyRequest) (*httptest.ResponseRecorder, apiEnvelope) {
	t.Helper()
	req.PreviewToken = h.preview(t, req).Token
	return h.call(t, http.MethodPost, "/policies/apply", req)
}

// policyHarness serves the real policy handlers over a fake cluster and a real store.
type policyHarness struct {
	gitopsHarness
	fake  *fakePolicyCluster
	svc   *policyService
	store *policyStore
	db    *failingDB
}

func newPolicyHarness(t *testing.T, fake *fakePolicyCluster) *policyHarness {
	t.Helper()
	clusters := guardStore(t)
	ctx := context.Background()
	cluster, err := clusters.create(ctx, ClusterInput{Name: strp("prod"), ServerURL: strp("https://k8s.example"), BearerToken: strp("t")})
	if err != nil {
		t.Fatal(err)
	}
	db := &failingDB{pluginDB: clusters.db}
	store := &policyStore{db: db}
	if err := store.ensureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	svc := newPolicyService(func(context.Context, string) (policyCluster, string, string, error) {
		return fake, cluster.ID, "", nil
	}, store)
	audit, log := &actorAudit{}, &captureLogger{}
	p := &KubernetesPlugin{store: clusters, policy: &policyRuntime{svc: svc}}
	p.host.Audit = audit
	p.host.Logger = log

	r := chi.NewRouter()
	r.Use(requestid.Middleware)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "alice"})
			next.ServeHTTP(w, req.WithContext(response.WithDetail(ctx)))
		})
	})
	r.Get("/policies", p.handlePolicies)
	r.Get("/policies/packs", p.handlePolicyPacks)
	r.Post("/policies/preview", p.handlePolicyPreview)
	r.Post("/policies/apply", p.handlePolicyApply)
	r.Post("/policies/revert", p.handlePolicyRevert)
	return &policyHarness{
		gitopsHarness: gitopsHarness{h: r, audit: audit, log: log, cluster: cluster.ID},
		fake:          fake, svc: svc, store: store, db: db,
	}
}

func checkReasons(v []PodViolation) string {
	var out []string
	for _, p := range v {
		for _, c := range p.Checks {
			out = append(out, p.Pod+":"+c.Reason)
		}
	}
	return strings.Join(out, ";")
}

// --- evaluator --------------------------------------------------------------

// TestPSSEvaluatorFixtures: a privileged hostPath pod fails baseline with both checks named;
// a compliant pod passes restricted; a plain pod passes baseline and fails restricted.
func TestPSSEvaluatorFixtures(t *testing.T) {
	pods := []corev1.Pod{privilegedPod("a", "bad"), compliantPod("a", "good"), plainPod("a", "plain")}
	baseline, err := violations(pods, pssBaseline, "v1.30")
	if err != nil {
		t.Fatal(err)
	}
	if len(baseline) != 1 || baseline[0].Pod != "bad" {
		t.Fatalf("baseline violations = %s, want only bad", checkReasons(baseline))
	}
	got := checkReasons(baseline)
	if !strings.Contains(got, "privileged") || !strings.Contains(got, "hostPath") {
		t.Errorf("baseline checks = %s, want privileged and hostPath", got)
	}
	restricted, err := violations(pods, pssRestricted, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range restricted {
		if v.Pod == "good" {
			t.Errorf("a compliant pod fails restricted: %s", checkReasons([]PodViolation{v}))
		}
	}
	if len(restricted) != 2 {
		t.Errorf("restricted violations = %s, want bad and plain", checkReasons(restricted))
	}
	for name, want := range map[string]string{"bad": pssPrivileged, "good": pssRestricted, "plain": pssBaseline} {
		var pod corev1.Pod
		for _, p := range pods {
			if p.Name == name {
				pod = p
			}
		}
		if level, _ := strictestLevel([]corev1.Pod{pod}, "v1.30"); level != want {
			t.Errorf("strictest level of %s = %s, want %s", name, level, want)
		}
	}
}

// --- labels -----------------------------------------------------------------

// TestPSSPatchesGolden pins the exact apply and revert bodies: the recommended pack writes
// all six labels at the cluster minor with the resourceVersion precondition, and revert
// restores what was there and removes what was not.
func TestPSSPatchesGolden(t *testing.T) {
	labels, err := pssPackLabels(packPSSBaseline, "v1.30")
	if err != nil {
		t.Fatal(err)
	}
	want := `{"metadata":{"resourceVersion":"42","labels":{"pod-security.kubernetes.io/audit":"restricted","pod-security.kubernetes.io/audit-version":"v1.30","pod-security.kubernetes.io/enforce":"baseline","pod-security.kubernetes.io/enforce-version":"v1.30","pod-security.kubernetes.io/warn":"restricted","pod-security.kubernetes.io/warn-version":"v1.30"}}}`
	if got := string(pssApplyPatch("42", labels)); got != want {
		t.Errorf("apply patch\n got %s\nwant %s", got, want)
	}
	observe, _ := pssPackLabels(packPSSObserve, "v1.30")
	if _, set := observe[pssLabelPrefix+"enforce"]; set {
		t.Error("observe-only sets the enforce label")
	}
	revert := string(pssRevertPatch("43", map[string]string{pssLabelPrefix + "enforce": "privileged"}))
	wantRevert := `{"metadata":{"resourceVersion":"43","labels":{"pod-security.kubernetes.io/audit":null,"pod-security.kubernetes.io/audit-version":null,"pod-security.kubernetes.io/enforce":"privileged","pod-security.kubernetes.io/enforce-version":null,"pod-security.kubernetes.io/warn":null,"pod-security.kubernetes.io/warn-version":null}}}`
	if revert != wantRevert {
		t.Errorf("revert patch\n got %s\nwant %s", revert, wantRevert)
	}
}

// TestPSSLabelInjectionRefused: only the three levels and v1.NN reach a label.
func TestPSSLabelInjectionRefused(t *testing.T) {
	for _, v := range []string{"latest", "v1.3x", "v2.30", "v1.300", "v1.30\n", "", "v1.30,evil=1"} {
		if _, err := pssPackLabels(packPSSBaseline, v); err == nil {
			t.Errorf("version %q accepted", v)
		}
	}
	for _, l := range []string{"Baseline", "root", "", "restricted "} {
		if validatePSSLevel(l) == nil {
			t.Errorf("level %q accepted", l)
		}
	}
	for _, ns := range []string{"", "Kube", "a/b", "a.b", strings.Repeat("a", 64)} {
		if validateNamespace(ns) == nil {
			t.Errorf("namespace %q accepted", ns)
		}
	}
	if _, err := pssPackLabels("pss-anything", "v1.30"); err == nil {
		t.Error("an unknown pack produced labels")
	}
	if m, err := parseServerMinor("1", "30+"); err != nil || m != 30 {
		t.Errorf("parseServerMinor(1, 30+) = %d, %v", m, err)
	}
}

// --- network packs ------------------------------------------------------------

// TestNetpolPackObjectsGolden pins every pack's server-side apply document.
func TestNetpolPackObjectsGolden(t *testing.T) {
	meta := func(pack string, n int) string {
		return `"metadata":{"labels":{"app.kubernetes.io/managed-by":"mcharbor","mcharbor.io/policy-pack":"` + pack +
			`"},"name":"mcharbor-pack-` + pack + `-` + strconv.Itoa(n) + `","namespace":"shop"}`
	}
	head := `{"apiVersion":"networking.k8s.io/v1","kind":"NetworkPolicy",`
	want := map[string][]string{
		packDenyIngress: {head + meta(packDenyIngress, 1) + `,"spec":{"podSelector":{},"policyTypes":["Ingress"]}}`},
		packDenyEgress: {
			head + meta(packDenyEgress, 1) + `,"spec":{"podSelector":{},"policyTypes":["Egress"]}}`,
			head + meta(packDenyEgress, 2) + `,"spec":{"egress":[{"ports":[{"port":53,"protocol":"UDP"},{"port":53,"protocol":"TCP"}],"to":[{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"kube-system"}},"podSelector":{"matchLabels":{"k8s-app":"kube-dns"}}}]}],"podSelector":{},"policyTypes":["Egress"]}}`,
		},
		packSameNamespace: {head + meta(packSameNamespace, 1) + `,"spec":{"ingress":[{"from":[{"podSelector":{}}]}],"podSelector":{},"policyTypes":["Ingress"]}}`},
		packFromNamespace: {head + meta(packFromNamespace, 1) + `,"spec":{"ingress":[{"from":[{"namespaceSelector":{"matchLabels":{"team":"edge"}}}]}],"podSelector":{},"policyTypes":["Ingress"]}}`},
	}
	for pack, docs := range want {
		var params map[string]string
		if pack == packFromNamespace {
			params = map[string]string{paramNamespaceLabelKey: "team", paramNamespaceLabelValue: "edge"}
		}
		_, bodies, err := netpolBodies(PolicyRequest{Namespace: "shop", Pack: pack, Params: params})
		if err != nil {
			t.Fatalf("%s: %v", pack, err)
		}
		if len(bodies) != len(docs) {
			t.Fatalf("%s renders %d objects, want %d", pack, len(bodies), len(docs))
		}
		for i := range docs {
			if string(bodies[i]) != docs[i] {
				t.Errorf("%s object %d\n got %s\nwant %s", pack, i+1, bodies[i], docs[i])
			}
		}
	}
	for _, bad := range []map[string]string{
		{paramNamespaceLabelKey: "team"},
		{paramNamespaceLabelKey: "bad key!", paramNamespaceLabelValue: "x"},
		{paramNamespaceLabelKey: "team", paramNamespaceLabelValue: "a b"},
	} {
		if _, err := packObjects("shop", packFromNamespace, bad); err == nil {
			t.Errorf("allow-from-namespace accepted %v", bad)
		}
	}
}

// TestRevertNeverSelectsUnlabelled is a property test: over generated label sets, revert
// selects an object only when it carries both pack labels (and the named pack, if any).
func TestRevertNeverSelectsUnlabelled(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	managed := []string{"", "mcharbor", "helm", "MCHARBOR"}
	packs := []string{"", packDenyIngress, packDenyEgress, "other"}
	names := []string{"np-1", "mcharbor-pack-default-deny-ingress-1", "mcharbor-pack-default-deny-ingress-9",
		"mcharbor-pack-default-deny-egress-2", "mcharbor-pack-other-1", "evil"}
	for round := 0; round < 2000; round++ {
		var policies []networkingv1.NetworkPolicy
		// Names are unique in a namespace, as the API server guarantees.
		perm := rng.Perm(len(names))
		for i := 0; i < 1+rng.Intn(len(names)); i++ {
			labels := map[string]string{}
			if m := managed[rng.Intn(len(managed))]; m != "" || rng.Intn(2) == 0 {
				labels[labelManagedBy] = m
			}
			if p := packs[rng.Intn(len(packs))]; p != "" || rng.Intn(2) == 0 {
				labels[labelPolicyPack] = p
			}
			policies = append(policies, networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{
				Name: names[perm[i]], Labels: labels,
			}})
		}
		recorded := map[string]string{}
		for _, n := range names {
			if rng.Intn(2) == 0 {
				recorded[n] = packs[1+rng.Intn(len(packs)-1)]
			}
		}
		byName := map[string]map[string]string{}
		for _, p := range policies {
			byName[p.Name] = p.Labels
		}
		for _, name := range revertTargets(policies, recorded) {
			l := byName[name]
			pack, isRecorded := recorded[name]
			if !strings.HasPrefix(name, packObjectPrefix) || !isRecorded || l[labelManagedBy] != labelManagedByMe || l[labelPolicyPack] != pack {
				t.Fatalf("round %d: revert selected %s (recorded %v as %q) with labels %v", round, name, isRecorded, pack, l)
			}
		}
	}
}

// TestRevertLeavesSpoofedLabelsAlone: objects carrying both McHarbor labels but not named
// by the record survive a revert, and so does a recorded name whose labels were stripped.
func TestRevertLeavesSpoofedLabelsAlone(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	h := newPolicyHarness(t, fake)
	if rec, env := h.apply(t, denyReq("shop", packDenyIngress)); rec.Code != http.StatusOK {
		t.Fatalf("apply = %d %q", rec.Code, env.Code)
	}
	spoof := map[string]string{labelManagedBy: labelManagedByMe, labelPolicyPack: packDenyIngress}
	for _, name := range []string{"mcharbor-pack-default-deny-ingress-9", "evil"} {
		fake.netpols["shop/"+name] = networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "shop", Labels: spoof}}
	}
	if rec, env := h.call(t, http.MethodPost, "/policies/revert", RevertRequest{Namespace: "shop", Kind: policyKindNetpol}); rec.Code != http.StatusOK {
		t.Fatalf("revert = %d %q", rec.Code, env.Code)
	}
	if strings.Join(fake.deleted, ",") != packObjectName(packDenyIngress, 1) {
		t.Errorf("deleted = %v, want only the recorded object", fake.deleted)
	}
	for _, name := range []string{"mcharbor-pack-default-deny-ingress-9", "evil"} {
		if _, kept := fake.netpols["shop/"+name]; !kept {
			t.Errorf("revert deleted %s, which the record never rendered", name)
		}
	}
}

// TestCoverageAndCNI: a podSelector {} policy is a default-deny for its directions; a policy
// on some pods is not; CNI detection names known DaemonSets and nothing else.
func TestCoverageAndCNI(t *testing.T) {
	objs, _ := packObjects("shop", packDenyIngress, nil)
	if c := coverageOf(objs); !c.IngressDefaultDeny || c.EgressDefaultDeny {
		t.Errorf("deny-ingress coverage = %+v", c)
	}
	egress, _ := packObjects("shop", packDenyEgress, nil)
	if c := coverageOf(egress); c.IngressDefaultDeny || !c.EgressDefaultDeny {
		t.Errorf("deny-egress coverage = %+v", c)
	}
	partial := networkingv1.NetworkPolicy{Spec: networkingv1.NetworkPolicySpec{
		PodSelector: metav1.LabelSelector{MatchLabels: map[string]string{"app": "db"}},
		PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress, networkingv1.PolicyTypeEgress},
	}}
	if c := coverageOf([]networkingv1.NetworkPolicy{partial}); c.IngressDefaultDeny || c.EgressDefaultDeny {
		t.Errorf("a policy on some pods counted as default-deny: %+v", c)
	}
	cni := detectCNI([]appsv1.DaemonSet{
		{ObjectMeta: metav1.ObjectMeta{Name: "kube-proxy"}},
		{ObjectMeta: metav1.ObjectMeta{Name: "kube-flannel-ds"}},
		{ObjectMeta: metav1.ObjectMeta{Name: "cilium"}},
	})
	if len(cni) != 2 || cni[0].Name != "Cilium" || !cni[0].EnforcesPolicy || cni[1].Name != "Flannel" || cni[1].EnforcesPolicy {
		t.Errorf("detectCNI = %+v", cni)
	}
}

// TestPolicyDrift: a changed label and a missing or edited pack object are drift; untouched
// state is not.
func TestPolicyDrift(t *testing.T) {
	spec, _ := pssPackLabels(packPSSBaseline, "v1.30")
	live := map[string]string{}
	for k, v := range spec {
		live[k] = v
	}
	if d := pssDrift(spec, live); len(d) != 0 {
		t.Errorf("untouched labels drift: %v", d)
	}
	live[pssLabelPrefix+"enforce"] = pssPrivileged
	if d := pssDrift(spec, live); len(d) != 1 || d[0] != pssLabelPrefix+"enforce" {
		t.Errorf("edited enforce label drift = %v", d)
	}

	tmpl := []netpolTemplate{{Pack: packDenyEgress}}
	objs, _ := packObjects("shop", packDenyEgress, nil)
	if d := netpolDrift("shop", tmpl, objs); len(d) != 0 {
		t.Errorf("untouched pack objects drift: %v", d)
	}
	if d := netpolDrift("shop", tmpl, objs[:1]); len(d) != 1 || d[0] != packObjectName(packDenyEgress, 2) {
		t.Errorf("missing allow-dns drift = %v", d)
	}
	edited := []networkingv1.NetworkPolicy{*objs[0].DeepCopy(), *objs[1].DeepCopy()}
	edited[1].Spec.Egress = nil
	if d := netpolDrift("shop", tmpl, edited); len(d) != 1 {
		t.Errorf("edited allow-dns drift = %v", d)
	}
	delete(edited[0].Labels, labelPolicyPack)
	if d := netpolDrift("shop", tmpl, edited); len(d) != 2 {
		t.Errorf("unlabelled object drift = %v", d)
	}
	obs := driftObservations(Cluster{ID: "c1", Name: "prod"}, map[string][]string{"shop": {"x"}, "web": nil})
	if len(obs) != 2 || !obs[0].Active || obs[1].Active || obs[0].SubjectID != "c1/shop" {
		t.Errorf("drift observations = %+v", obs)
	}
}

// --- handlers -----------------------------------------------------------------

// TestPolicySystemNamespaceRefused: enforce and default-deny are refused on system and
// McHarbor namespaces before anything is written; observe-only goes through.
func TestPolicySystemNamespaceRefused(t *testing.T) {
	for _, tc := range []struct{ ns, pack string }{
		{"kube-system", packPSSBaseline}, {"kube-public", packPSSRestricted}, {"kube-node-lease", packPSSBaseline},
		{"mcharbor-agent", packPSSRestricted}, {"kube-system", packDenyEgress},
	} {
		h := newPolicyHarness(t, newFakePolicyCluster(tc.ns))
		rec, env := h.apply(t, PolicyRequest{Namespace: tc.ns, Pack: tc.pack, AcknowledgeViolations: true, ConfirmNamespace: tc.ns})
		if rec.Code != http.StatusConflict || env.Code != codePolicySystemNamespace {
			t.Errorf("%s on %s = %d %q, want 409 %q", tc.pack, tc.ns, rec.Code, env.Code, codePolicySystemNamespace)
		}
		if len(h.fake.patches) != 0 || len(h.fake.applied) != 0 || len(h.audit.events) != 0 {
			t.Errorf("%s on %s wrote %d patches, %d objects, %d audits", tc.pack, tc.ns, len(h.fake.patches), len(h.fake.applied), len(h.audit.events))
		}
	}
	h := newPolicyHarness(t, newFakePolicyCluster("kube-system"))
	rec, env := h.apply(t, PolicyRequest{Namespace: "kube-system", Pack: packPSSObserve})
	if rec.Code != http.StatusOK || len(h.fake.patches) != 1 {
		t.Fatalf("observe-only on kube-system = %d %q, patches %d", rec.Code, env.Code, len(h.fake.patches))
	}
}

// TestPolicyEnforceNeedsAcknowledgement: with violating pods, enforce is refused until the
// request acknowledges them and types the namespace; then it is written with the
// resourceVersion precondition, stored, and audited at warning.
func TestPolicyEnforceNeedsAcknowledgement(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	fake.podList = []corev1.Pod{privilegedPod("shop", "bad"), compliantPod("shop", "good")}
	h := newPolicyHarness(t, fake)

	_, env := h.call(t, http.MethodPost, "/policies/preview", PolicyRequest{Namespace: "shop", Pack: packPSSBaseline})
	raw, _ := json.Marshal(env.Data)
	var preview PolicyPreview
	if err := json.Unmarshal(raw, &preview); err != nil {
		t.Fatal(err)
	}
	if !preview.NeedsAcknowledge || len(preview.Violations) != 1 || preview.Version != "v1.30" || fake.dryRuns != 1 {
		t.Fatalf("preview = %+v, dry runs %d", preview, fake.dryRuns)
	}

	for _, req := range []PolicyRequest{
		{Namespace: "shop", Pack: packPSSBaseline},
		{Namespace: "shop", Pack: packPSSBaseline, AcknowledgeViolations: true},
		{Namespace: "shop", Pack: packPSSBaseline, AcknowledgeViolations: true, ConfirmNamespace: "shopp"},
	} {
		rec, env := h.apply(t, req)
		if rec.Code != http.StatusConflict || env.Code != codePolicyUnacknowledged {
			t.Errorf("apply %+v = %d %q, want 409 %q", req, rec.Code, env.Code, codePolicyUnacknowledged)
		}
	}
	if len(fake.patches) != 0 {
		t.Fatalf("an unacknowledged enforce patched the namespace: %v", fake.patches)
	}

	rec, env := h.apply(t, PolicyRequest{Namespace: "shop", Pack: packPSSBaseline, AcknowledgeViolations: true, ConfirmNamespace: "shop"})
	if rec.Code != http.StatusOK {
		t.Fatalf("acknowledged apply = %d %q", rec.Code, env.Code)
	}
	if len(fake.patches) != 1 || !strings.Contains(fake.patches[0], `"resourceVersion":"1"`) {
		t.Errorf("patches = %v, want one with resourceVersion 1", fake.patches)
	}
	if got := fake.ns["shop"].Labels[pssLabelPrefix+"enforce"]; got != pssBaseline {
		t.Errorf("enforce label = %q", got)
	}
	if len(h.audit.events) != 1 || h.audit.events[0].Action != auditPolicyApplied || h.audit.events[0].Severity != "warning" {
		t.Errorf("audit = %+v, want one %s at warning", h.audit.events, auditPolicyApplied)
	}
	if a, found, _ := h.store.get(context.Background(), h.cluster, "shop", policyKindPSS); !found || a.Pack != packPSSBaseline {
		t.Errorf("stored assignment = %+v found %v", a, found)
	}
}

// TestPolicyRevertRestoresAndDeletesOnlyOwned: a PSS revert puts back the labels from before
// the first apply (a re-apply does not overwrite them); a network revert deletes only the
// pack's labelled objects and leaves a foreign policy alone.
func TestPolicyRevertRestoresAndDeletesOnlyOwned(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	fake.ns["shop"].Labels[pssLabelPrefix+"warn"] = pssBaseline
	fake.netpols["shop/theirs"] = networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{
		Name: "theirs", Namespace: "shop", Labels: map[string]string{labelPolicyPack: packDenyIngress},
	}}
	h := newPolicyHarness(t, fake)
	for _, pack := range []string{packPSSObserve, packPSSRestricted} {
		if rec, env := h.apply(t, PolicyRequest{Namespace: "shop", Pack: pack}); rec.Code != http.StatusOK {
			t.Fatalf("apply %s = %d %q", pack, rec.Code, env.Code)
		}
	}
	if rec, env := h.call(t, http.MethodPost, "/policies/revert", RevertRequest{Namespace: "shop", Kind: policyKindPSS}); rec.Code != http.StatusOK {
		t.Fatalf("revert = %d %q", rec.Code, env.Code)
	}
	if got := pssLabelsOf(fake.ns["shop"].Labels); len(got) != 1 || got[pssLabelPrefix+"warn"] != pssBaseline {
		t.Errorf("labels after revert = %v, want only warn=baseline", got)
	}
	last := h.audit.events[len(h.audit.events)-1]
	if last.Action != auditPolicyReverted || last.Severity != "warning" {
		t.Errorf("revert audit = %+v", last)
	}

	if rec, env := h.apply(t, denyReq("shop", packDenyEgress)); rec.Code != http.StatusOK {
		t.Fatalf("apply deny-egress = %d %q", rec.Code, env.Code)
	}
	if rec, env := h.apply(t, denyReq("shop", packDenyIngress)); rec.Code != http.StatusOK {
		t.Fatalf("apply deny-ingress = %d %q", rec.Code, env.Code)
	}
	if rec, env := h.call(t, http.MethodPost, "/policies/revert", RevertRequest{Namespace: "shop", Kind: policyKindNetpol, Pack: packDenyEgress}); rec.Code != http.StatusOK {
		t.Fatalf("revert deny-egress = %d %q", rec.Code, env.Code)
	}
	if strings.Join(fake.deleted, ",") != "mcharbor-pack-default-deny-egress-1,mcharbor-pack-default-deny-egress-2" {
		t.Errorf("deleted = %v", fake.deleted)
	}
	if _, kept := fake.netpols["shop/theirs"]; !kept {
		t.Error("revert deleted a policy McHarbor did not label")
	}
	if a, found, _ := h.store.get(context.Background(), h.cluster, "shop", policyKindNetpol); !found || a.Pack != packDenyIngress {
		t.Errorf("remaining network assignment = %+v %v", a, found)
	}
	rec, env := h.call(t, http.MethodPost, "/policies/revert", RevertRequest{Namespace: "shop", Kind: policyKindPSS})
	if rec.Code != http.StatusNotFound || env.Code != codePolicyNotAssigned {
		t.Errorf("revert with nothing applied = %d %q", rec.Code, env.Code)
	}
}

// TestPolicyForeignObjectRefused: a pack never takes over an object with its name that
// McHarbor did not label.
func TestPolicyForeignObjectRefused(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	name := packObjectName(packDenyIngress, 1)
	fake.netpols["shop/"+name] = networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "shop"}}
	h := newPolicyHarness(t, fake)
	req := denyReq("shop", packDenyIngress)
	rec, env := h.call(t, http.MethodPost, "/policies/preview", req)
	if rec.Code != http.StatusConflict || env.Code != codePolicyForeignObject {
		t.Errorf("preview over a foreign object = %d %q", rec.Code, env.Code)
	}
	// The preview still computes its token; apply with it reaches the same refusal.
	p, _, _ := h.svc.Preview(context.Background(), "", req)
	req.PreviewToken = p.Token
	rec, env = h.call(t, http.MethodPost, "/policies/apply", req)
	if rec.Code != http.StatusConflict || env.Code != codePolicyForeignObject || len(fake.applied) != 0 {
		t.Errorf("apply over a foreign object = %d %q, applied %v", rec.Code, env.Code, fake.applied)
	}
	if _, found, _ := h.store.get(context.Background(), h.cluster, "shop", policyKindNetpol); found {
		t.Error("a refused apply left a record")
	}
}

// TestPolicyApplyNeedsFreshPreview: apply without a token, or after the namespace or its
// network policies moved since the preview, is refused before anything is written.
func TestPolicyApplyNeedsFreshPreview(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	h := newPolicyHarness(t, fake)
	req := PolicyRequest{Namespace: "shop", Pack: packPSSObserve}
	rec, env := h.call(t, http.MethodPost, "/policies/apply", req)
	if rec.Code != http.StatusConflict || env.Code != codePolicyPreviewStale {
		t.Errorf("apply without a preview = %d %q", rec.Code, env.Code)
	}
	req.PreviewToken = h.preview(t, req).Token
	fake.ns["shop"].ResourceVersion = "7"
	rec, env = h.call(t, http.MethodPost, "/policies/apply", req)
	if rec.Code != http.StatusConflict || env.Code != codePolicyPreviewStale {
		t.Errorf("apply after the namespace moved = %d %q", rec.Code, env.Code)
	}
	req.PreviewToken = h.preview(t, req).Token
	fake.netpols["shop/other"] = networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: "other", Namespace: "shop", ResourceVersion: "3"}}
	rec, env = h.call(t, http.MethodPost, "/policies/apply", req)
	if rec.Code != http.StatusConflict || env.Code != codePolicyPreviewStale {
		t.Errorf("apply after a network policy appeared = %d %q", rec.Code, env.Code)
	}
	if len(fake.patches) != 0 {
		t.Errorf("a stale apply patched: %v", fake.patches)
	}
	req.PreviewToken = h.preview(t, req).Token
	if rec, env = h.call(t, http.MethodPost, "/policies/apply", req); rec.Code != http.StatusOK {
		t.Errorf("apply with a fresh preview = %d %q", rec.Code, env.Code)
	}
}

// TestPolicyDenyPackNeedsTypedNamespace: every default-deny pack needs the acknowledgement
// and the typed namespace, like an enforce over violations.
func TestPolicyDenyPackNeedsTypedNamespace(t *testing.T) {
	for _, pack := range []string{packDenyIngress, packDenyEgress} {
		fake := newFakePolicyCluster("shop")
		h := newPolicyHarness(t, fake)
		if p := h.preview(t, PolicyRequest{Namespace: "shop", Pack: pack}); !p.NeedsAcknowledge || !p.Denies {
			t.Errorf("%s preview = %+v, want needsAcknowledge and denies", pack, p)
		}
		rec, env := h.apply(t, PolicyRequest{Namespace: "shop", Pack: pack, AcknowledgeViolations: true, ConfirmNamespace: "x"})
		if rec.Code != http.StatusConflict || env.Code != codePolicyUnacknowledged || len(fake.applied) != 0 {
			t.Errorf("%s without the typed namespace = %d %q, applied %v", pack, rec.Code, env.Code, fake.applied)
		}
	}
}

// TestPolicyTruncatedPodsNeedAcknowledgement: past the pod bound an enforce cannot know every
// violation, so it needs the acknowledgement even when none was found.
func TestPolicyTruncatedPodsNeedAcknowledgement(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	fake.truncatePods = true
	h := newPolicyHarness(t, fake)
	if p := h.preview(t, PolicyRequest{Namespace: "shop", Pack: packPSSRestricted}); !p.NeedsAcknowledge || !p.Truncated {
		t.Fatalf("preview = %+v, want needsAcknowledge and truncated", p)
	}
	rec, env := h.apply(t, PolicyRequest{Namespace: "shop", Pack: packPSSRestricted})
	if rec.Code != http.StatusConflict || env.Code != codePolicyUnacknowledged {
		t.Errorf("unacknowledged truncated enforce = %d %q", rec.Code, env.Code)
	}
}

// TestPolicyNetpolAppliesAllowBeforeDeny: the DNS allowance is in place before the egress
// default-deny is written.
func TestPolicyNetpolAppliesAllowBeforeDeny(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	h := newPolicyHarness(t, fake)
	if rec, env := h.apply(t, denyReq("shop", packDenyEgress)); rec.Code != http.StatusOK {
		t.Fatalf("apply = %d %q", rec.Code, env.Code)
	}
	want := packObjectName(packDenyEgress, 2) + "," + packObjectName(packDenyEgress, 1)
	if got := strings.Join(fake.applied, ","); got != want {
		t.Errorf("apply order = %s, want %s", got, want)
	}
	if a, _, _ := h.store.get(context.Background(), h.cluster, "shop", policyKindNetpol); a.State != policyStateApplied {
		t.Errorf("state = %q, want applied", a.State)
	}
}

// TestPolicyNetpolPartialFailureRollsBack: when the deny object fails, the DNS allowance this
// attempt created is deleted again, the record is failed, and revert still clears it.
func TestPolicyNetpolPartialFailureRollsBack(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	fake.failApply = map[string]error{packObjectName(packDenyEgress, 1): errors.New("injected apply failure")}
	h := newPolicyHarness(t, fake)
	if rec, _ := h.apply(t, denyReq("shop", packDenyEgress)); rec.Code == http.StatusOK {
		t.Fatal("a failed apply answered 200")
	}
	if len(fake.netpols) != 0 || strings.Join(fake.deleted, ",") != packObjectName(packDenyEgress, 2) {
		t.Errorf("left %d objects, deleted %v; want the allow-dns object rolled back", len(fake.netpols), fake.deleted)
	}
	a, found, _ := h.store.get(context.Background(), h.cluster, "shop", policyKindNetpol)
	if !found || a.State != policyStateFailed {
		t.Fatalf("record = %+v found %v, want failed", a, found)
	}
	if rec, env := h.call(t, http.MethodPost, "/policies/revert", RevertRequest{Namespace: "shop", Kind: policyKindNetpol}); rec.Code != http.StatusOK {
		t.Errorf("revert of a failed record = %d %q", rec.Code, env.Code)
	}
	if _, found, _ := h.store.get(context.Background(), h.cluster, "shop", policyKindNetpol); found {
		t.Error("revert left the failed record")
	}
}

// TestPolicyNetpolStoreFailureRollsBack: objects applied but the record cannot be completed:
// every object is deleted again (deny first) and the record stays revertable.
func TestPolicyNetpolStoreFailureRollsBack(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	h := newPolicyHarness(t, fake)
	h.db.match = "SET state"
	if rec, _ := h.apply(t, denyReq("shop", packDenyEgress)); rec.Code == http.StatusOK {
		t.Fatal("apply answered 200 though its record could not be completed")
	}
	want := packObjectName(packDenyEgress, 1) + "," + packObjectName(packDenyEgress, 2)
	if len(fake.netpols) != 0 || strings.Join(fake.deleted, ",") != want {
		t.Errorf("left %d objects, deleted %v; want %s", len(fake.netpols), fake.deleted, want)
	}
	h.db.match = ""
	if a, found, _ := h.store.get(context.Background(), h.cluster, "shop", policyKindNetpol); !found || a.State != policyStateApplying {
		t.Errorf("record = %+v found %v, want it left applying", a, found)
	}
}

// TestPolicyRecordWrittenBeforeCluster: a store that cannot write the record stops the apply
// before the cluster is touched.
func TestPolicyRecordWrittenBeforeCluster(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	h := newPolicyHarness(t, fake)
	h.db.match = "INSERT INTO plugin_kubernetes_policy_assignments"
	if rec, _ := h.apply(t, denyReq("shop", packDenyEgress)); rec.Code == http.StatusOK {
		t.Fatal("apply answered 200 without a record")
	}
	if rec, _ := h.apply(t, PolicyRequest{Namespace: "shop", Pack: packPSSObserve}); rec.Code == http.StatusOK {
		t.Fatal("PSS apply answered 200 without a record")
	}
	if len(fake.applied) != 0 || len(fake.patches) != 0 {
		t.Errorf("cluster written without a record: applied %v, patches %v", fake.applied, fake.patches)
	}
}

// TestPolicyPSSFailures: a failed label patch leaves the record failed and revertable; a
// patch that succeeded but whose record cannot be completed is patched back.
func TestPolicyPSSFailures(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	fake.failPatch = 1
	h := newPolicyHarness(t, fake)
	if rec, _ := h.apply(t, PolicyRequest{Namespace: "shop", Pack: packPSSObserve}); rec.Code == http.StatusOK {
		t.Fatal("a failed patch answered 200")
	}
	if a, _, _ := h.store.get(context.Background(), h.cluster, "shop", policyKindPSS); a.State != policyStateFailed {
		t.Errorf("state after a failed patch = %q", a.State)
	}
	if rec, env := h.call(t, http.MethodPost, "/policies/revert", RevertRequest{Namespace: "shop", Kind: policyKindPSS}); rec.Code != http.StatusOK {
		t.Errorf("revert of a failed record = %d %q", rec.Code, env.Code)
	}

	fake2 := newFakePolicyCluster("web")
	fake2.ns["web"].Labels[pssLabelPrefix+"warn"] = pssBaseline
	h2 := newPolicyHarness(t, fake2)
	h2.db.match = "SET state"
	if rec, _ := h2.apply(t, PolicyRequest{Namespace: "web", Pack: packPSSObserve}); rec.Code == http.StatusOK {
		t.Fatal("apply answered 200 though its record could not be completed")
	}
	if got := pssLabelsOf(fake2.ns["web"].Labels); len(got) != 1 || got[pssLabelPrefix+"warn"] != pssBaseline {
		t.Errorf("labels after rollback = %v, want only warn=baseline", got)
	}
	if len(fake2.patches) != 2 {
		t.Errorf("patches = %d, want the apply and its rollback", len(fake2.patches))
	}
}

// TestEffectiveEnforceLevel: an enforce label PSA cannot parse is enforced as restricted.
func TestEffectiveEnforceLevel(t *testing.T) {
	for in, want := range map[string]string{"": pssPrivileged, "baseline": pssBaseline, "Baseline": pssRestricted, "nonsense": pssRestricted} {
		if got := effectiveEnforceLevel(in); got != want {
			t.Errorf("effectiveEnforceLevel(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestPolicyOverview: the check reports levels, violations, coverage, packs and drift, and
// a refused list names the verb and resource.
func TestPolicyOverview(t *testing.T) {
	fake := newFakePolicyCluster("shop", "web")
	fake.podList = []corev1.Pod{privilegedPod("shop", "bad"), plainPod("web", "plain")}
	h := newPolicyHarness(t, fake)
	if rec, env := h.apply(t, denyReq("web", packDenyIngress)); rec.Code != http.StatusOK {
		t.Fatalf("apply = %d %q", rec.Code, env.Code)
	}
	delete(fake.netpols, "web/"+packObjectName(packDenyIngress, 1))
	h.svc.invalidate(h.cluster)

	rec, env := h.call(t, http.MethodGet, "/policies", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview = %d %q", rec.Code, env.Code)
	}
	raw, _ := json.Marshal(env.Data)
	var o PolicyOverview
	if err := json.Unmarshal(raw, &o); err != nil {
		t.Fatal(err)
	}
	if len(o.Namespaces) != 2 || o.Version != "v1.30" {
		t.Fatalf("overview = %+v", o)
	}
	shop, web := o.Namespaces[0], o.Namespaces[1]
	if shop.Level != pssPrivileged || len(shop.TargetViolations) != 1 || shop.Coverage.IngressDefaultDeny {
		t.Errorf("shop = %+v", shop)
	}
	if web.Level != pssBaseline || len(web.Packs) != 1 || len(web.Drift) != 1 {
		t.Errorf("web = %+v", web)
	}
	rows := facetProjector{cluster: Cluster{ID: h.cluster, Name: "prod"}}.policyExposureRows(o)
	var vias []string
	for _, r := range rows {
		vias = append(vias, r.Owner+":"+r.Via)
	}
	if strings.Join(vias, ",") != "shop:no ingress default-deny,shop:pss below baseline,web:no ingress default-deny" {
		t.Errorf("exposure rows = %v", vias)
	}

	fake.forbidPods = true
	h.svc.invalidate(h.cluster)
	rec, env = h.call(t, http.MethodGet, "/policies", nil)
	if rec.Code != http.StatusBadGateway || env.Code != codePolicyClusterForbidden || !strings.Contains(env.Detail, "list pods") {
		t.Errorf("forbidden check = %d %q %q", rec.Code, env.Code, env.Detail)
	}
}

// TestPolicyPacksCatalog: the recommended pack is the baseline one and only
// allow-from-namespace takes parameters.
func TestPolicyPacksCatalog(t *testing.T) {
	for _, p := range policyPacks() {
		if p.Recommended != (p.Key == packPSSBaseline) {
			t.Errorf("%s recommended = %v", p.Key, p.Recommended)
		}
		if (len(p.Params) > 0) != (p.Key == packFromNamespace) {
			t.Errorf("%s params = %v", p.Key, p.Params)
		}
	}
}
