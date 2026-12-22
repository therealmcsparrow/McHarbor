// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blockblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/container"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// Upload tuning. A block is the unit staged to Azure; blocks in flight cost
// blockSize*concurrency bytes of memory, and a blob holds at most 50,000
// blocks, so 16 MiB blocks reach roughly 800 GiB.
const (
	defaultBlockSize   int64 = 16 << 20
	defaultConcurrency       = 4
	defaultRetries           = 3
)

// clientEnv carries the knobs tests replace; the zero value is production.
type clientEnv struct {
	transport   policy.Transporter
	retries     int32 // 0 means defaultRetries, negative disables retries
	blockSize   int64
	concurrency int
	pageSize    int32 // List page size; 0 lets Azure choose
	now         func() time.Time
	// newEntra builds the Entra ID credential. Tests swap it to observe the
	// selection without a live tenant.
	newEntra func(c azureConfig, o *azidentity.ClientSecretCredentialOptions) (azcore.TokenCredential, error)
	// credTransport carries managed and workload identity token requests. Production leaves it
	// nil: the identity endpoint is link-local, which the blob transport refuses.
	credTransport policy.Transporter
	// getenv reads the identity variables the platform injects; nil means os.Getenv.
	getenv func(string) string
	// credTimeout bounds one token request; 0 means defaultCredTimeout.
	credTimeout time.Duration
}

// azureClient implements the storage adapter contract. It holds no
// per-destination state, so concurrent calls from the host are safe.
type azureClient struct {
	env clientEnv

	credMu sync.Mutex
	creds  map[string]azcore.TokenCredential
}

// newAzureClient returns the production client.
func newAzureClient() *azureClient { return &azureClient{} }

var (
	_ plugin.StorageAdapterClient = (*azureClient)(nil)
	_ plugin.RicherStorageTester  = (*azureClient)(nil)
)

func (c *azureClient) clock() time.Time {
	if c.env.now != nil {
		return c.env.now()
	}
	return time.Now()
}

// session is a validated config bound to a container client.
type session struct {
	cfg       azureConfig
	container *container.Client
	blockSize int64
	workers   int
	pageSize  int32
}

// open validates cfg and builds the container client for the configured
// auth method.
func (c *azureClient) open(cfg map[string]string) (*session, error) {
	ac, err := parseConfig(cfg, c.clock())
	if err != nil {
		return nil, sanitize(ac, err)
	}
	copts := &container.ClientOptions{ClientOptions: azcore.ClientOptions{
		Transport: c.env.transport,
		Retry:     policy.RetryOptions{MaxRetries: c.retryCount()},
	}}
	if copts.Transport == nil {
		copts.Transport = guardedHTTPClient
	}

	var cc *container.Client
	switch ac.auth {
	case authAccountKey:
		cred, kerr := container.NewSharedKeyCredential(ac.account, ac.accountKey)
		if kerr != nil {
			return nil, fieldErr(cfgAccountKey, "is not a usable storage account key")
		}
		cc, err = container.NewClientWithSharedKeyCredential(ac.containerURL(), cred, copts)
	case authSAS:
		cc, err = container.NewClientWithNoCredential(ac.containerURL()+"?"+ac.sasToken, copts)
	case authManagedIdentity, authWorkloadIdentity:
		cred, cerr := c.identityCredential(&ac)
		if cerr != nil {
			return nil, classify(ac, cerr)
		}
		cc, err = container.NewClient(ac.containerURL(), cred, copts)
	case authEntraID:
		eo := &azidentity.ClientSecretCredentialOptions{ClientOptions: copts.ClientOptions}
		if ac.authorityURL != "" {
			eo.Cloud.ActiveDirectoryAuthorityHost = ac.authorityURL
		}
		mk := c.env.newEntra
		if mk == nil {
			mk = defaultEntraCredential
		}
		cred, cerr := mk(ac, eo)
		if cerr != nil {
			return nil, fieldErr(cfgTenantID, "cannot build an Entra ID credential: %s", ac.redact(cerr.Error()))
		}
		cc, err = container.NewClient(ac.containerURL(), cred, copts)
	}
	if err != nil {
		return nil, classify(ac, err)
	}

	s := &session{cfg: ac, container: cc, blockSize: c.env.blockSize, workers: c.env.concurrency, pageSize: c.env.pageSize}
	if s.blockSize <= 0 {
		s.blockSize = defaultBlockSize
	}
	if s.workers <= 0 {
		s.workers = defaultConcurrency
	}
	return s, nil
}

func (c *azureClient) retryCount() int32 {
	switch {
	case c.env.retries < 0:
		return -1
	case c.env.retries == 0:
		return defaultRetries
	}
	return c.env.retries
}

func (c *azureClient) getenv(k string) string {
	if c.env.getenv != nil {
		return c.env.getenv(k)
	}
	return os.Getenv(k)
}

// maxCachedCredentials bounds the credential cache; destinations are few, so a reset is rare.
const maxCachedCredentials = 32

// defaultCredTimeout caps one token request. A host with no managed identity endpoint makes
// azidentity retry the link-local address for a long time; the operator should read the
// cause within this window, not when the backup's own deadline fires.
const defaultCredTimeout = 20 * time.Second

// boundedCredential gives every token request its own deadline and turns a timeout into a
// message that names the credential, so it classifies as a sign-in failure, not a blob timeout.
type boundedCredential struct {
	inner   azcore.TokenCredential
	name    string
	timeout time.Duration
}

func (b boundedCredential) GetToken(ctx context.Context, o policy.TokenRequestOptions) (azcore.AccessToken, error) {
	cctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	tok, err := b.inner.GetToken(cctx, o)
	if err != nil && cctx.Err() != nil && ctx.Err() == nil {
		return tok, fmt.Errorf("%s: no token within %s", b.name, b.timeout)
	}
	return tok, err
}

// identityCredential returns the managed or workload identity credential for ac. It is built
// once per identity and reused: azidentity keeps the access token in the credential, so a
// backup that opens a session per block does not call the identity endpoint per request, and
// the token is renewed shortly before it expires.
func (c *azureClient) identityCredential(ac *azureConfig) (azcore.TokenCredential, error) {
	opts := azcore.ClientOptions{Transport: c.env.credTransport}
	var key string
	switch ac.auth {
	case authManagedIdentity:
		if h := c.getenv("IDENTITY_HEADER"); h != "" {
			ac.extraSecrets = append(ac.extraSecrets, h)
		}
		key = strings.Join([]string{ac.auth, ac.clientID, c.getenv("IDENTITY_ENDPOINT")}, "|")
	default:
		if ac.tenantID == "" {
			ac.tenantID = c.getenv("AZURE_TENANT_ID")
		}
		if ac.clientID == "" {
			ac.clientID = c.getenv("AZURE_CLIENT_ID")
		}
		ac.tokenFile = c.getenv("AZURE_FEDERATED_TOKEN_FILE")
		if ac.authorityURL == "" {
			ac.authorityURL = c.getenv("AZURE_AUTHORITY_HOST")
		}
		for _, m := range []struct{ key, val string }{
			{"AZURE_TENANT_ID or " + cfgTenantID, ac.tenantID},
			{"AZURE_CLIENT_ID or " + cfgClientID, ac.clientID},
			{"AZURE_FEDERATED_TOKEN_FILE", ac.tokenFile},
		} {
			if m.val == "" {
				return nil, fieldErr(cfgAuthMethod, "workload identity needs %s; run McHarbor in an AKS pod with the workload identity webhook enabled", m.key)
			}
		}
		if !guidRe.MatchString(ac.tenantID) || !guidRe.MatchString(ac.clientID) {
			return nil, fieldErr(cfgAuthMethod, "AZURE_TENANT_ID and AZURE_CLIENT_ID must be GUIDs")
		}
		u, perr := url.Parse(ac.authorityURL)
		if ac.authorityURL != "" && (perr != nil || u.Scheme != "https" || u.Host == "") {
			return nil, fieldErr(cfgAuthorityHost, "must be an https URL such as https://login.microsoftonline.us/")
		}
		if opts.Transport == nil {
			opts.Transport = guardedHTTPClient
		}
		if ac.authorityURL != "" {
			opts.Cloud.ActiveDirectoryAuthorityHost = ac.authorityURL
		}
		key = strings.Join([]string{ac.auth, ac.tenantID, ac.clientID, ac.authorityURL, ac.tokenFile}, "|")
	}

	c.credMu.Lock()
	defer c.credMu.Unlock()
	if cred, ok := c.creds[key]; ok {
		return cred, nil
	}
	var cred azcore.TokenCredential
	var err error
	if ac.auth == authManagedIdentity {
		mo := &azidentity.ManagedIdentityCredentialOptions{ClientOptions: opts}
		if ac.clientID != "" {
			mo.ID = azidentity.ClientID(ac.clientID)
		}
		cred, err = azidentity.NewManagedIdentityCredential(mo)
	} else {
		cred, err = azidentity.NewWorkloadIdentityCredential(&azidentity.WorkloadIdentityCredentialOptions{
			ClientOptions: opts, TenantID: ac.tenantID, ClientID: ac.clientID, TokenFilePath: ac.tokenFile,
		})
	}
	if err != nil {
		return nil, err
	}
	timeout := c.env.credTimeout
	if timeout <= 0 {
		timeout = defaultCredTimeout
	}
	name := "WorkloadIdentityCredential"
	if ac.auth == authManagedIdentity {
		name = "ManagedIdentityCredential"
	}
	cred = boundedCredential{inner: cred, name: name, timeout: timeout}
	if c.creds == nil || len(c.creds) >= maxCachedCredentials {
		c.creds = map[string]azcore.TokenCredential{}
	}
	c.creds[key] = cred
	return cred, nil
}

func defaultEntraCredential(c azureConfig, o *azidentity.ClientSecretCredentialOptions) (azcore.TokenCredential, error) {
	return azidentity.NewClientSecretCredential(c.tenantID, c.clientID, c.clientSecret, o)
}

// Test confirms the credentials work and the container exists.
func (c *azureClient) Test(ctx context.Context, cfg map[string]string) error {
	s, err := c.open(cfg)
	if err != nil {
		return err
	}
	return s.probeContainer(ctx)
}

func (s *session) probeContainer(ctx context.Context) error {
	if _, err := s.container.GetProperties(ctx, nil); err != nil {
		return classify(s.cfg, err)
	}
	return nil
}

// Upload streams r to the blob in blocks, so a backup larger than memory is
// never buffered whole.
func (c *azureClient) Upload(ctx context.Context, cfg map[string]string, key string, r io.Reader) error {
	s, err := c.open(cfg)
	if err != nil {
		return err
	}
	return s.upload(ctx, key, r)
}

func (s *session) upload(ctx context.Context, key string, r io.Reader) error {
	name, err := s.cfg.blobName(key)
	if err != nil {
		return sanitize(s.cfg, err)
	}
	bb := s.container.NewBlockBlobClient(name)
	_, err = bb.UploadStream(ctx, r, &blockblob.UploadStreamOptions{
		BlockSize:   s.blockSize,
		Concurrency: s.workers,
	})
	if err != nil {
		return classify(s.cfg, err)
	}
	return nil
}

// Download returns a reader that resumes after a dropped connection.
func (c *azureClient) Download(ctx context.Context, cfg map[string]string, key string) (io.ReadCloser, error) {
	s, err := c.open(cfg)
	if err != nil {
		return nil, err
	}
	return s.download(ctx, key)
}

func (s *session) download(ctx context.Context, key string) (io.ReadCloser, error) {
	name, err := s.cfg.blobName(key)
	if err != nil {
		return nil, sanitize(s.cfg, err)
	}
	resp, err := s.container.NewBlobClient(name).DownloadStream(ctx, nil)
	if err != nil {
		return nil, classify(s.cfg, err)
	}
	return &sanitizedReader{rc: resp.NewRetryReader(ctx, &blob.RetryReaderOptions{MaxRetries: 3}), cfg: s.cfg}, nil
}

// sanitizedReader scrubs read errors, which come straight from the HTTP client
// and carry the request URL, query string included.
type sanitizedReader struct {
	rc  io.ReadCloser
	cfg azureConfig
}

func (r *sanitizedReader) Read(p []byte) (int, error) {
	n, err := r.rc.Read(p)
	if err != nil && err != io.EOF {
		err = classify(r.cfg, err)
	}
	return n, err
}

func (r *sanitizedReader) Close() error { return sanitize(r.cfg, r.rc.Close()) }

// Delete removes the blob. A missing blob is not an error. Snapshots are left
// alone: Azure refuses to delete a base blob that still has them, and that
// refusal is reported rather than worked around.
func (c *azureClient) Delete(ctx context.Context, cfg map[string]string, key string) error {
	s, err := c.open(cfg)
	if err != nil {
		return err
	}
	return s.remove(ctx, key)
}

func (s *session) remove(ctx context.Context, key string) error {
	name, err := s.cfg.blobName(key)
	if err != nil {
		return sanitize(s.cfg, err)
	}
	_, err = s.container.NewBlobClient(name).Delete(ctx, nil)
	if err != nil {
		if e := classify(s.cfg, err); !isErr(e, errBlobMissing) {
			return e
		}
	}
	return nil
}

// List pages through every blob under the prefix. Keys come back relative to
// the configured prefix, matching what Upload accepts.
func (c *azureClient) List(ctx context.Context, cfg map[string]string, prefix string) ([]plugin.StorageObject, error) {
	s, err := c.open(cfg)
	if err != nil {
		return nil, err
	}
	rel := strings.TrimLeft(strings.ReplaceAll(prefix, "\\", "/"), "/")
	full := s.cfg.prefix + rel
	opts := &container.ListBlobsFlatOptions{Prefix: &full}
	if s.pageSize > 0 {
		opts.MaxResults = &s.pageSize
	}
	pager := s.container.NewListBlobsFlatPager(opts)

	var out []plugin.StorageObject
	for pager.More() {
		page, perr := pager.NextPage(ctx)
		if perr != nil {
			return nil, classify(s.cfg, perr)
		}
		for _, it := range page.Segment.BlobItems {
			if it == nil || it.Name == nil {
				continue
			}
			o := plugin.StorageObject{Key: strings.TrimPrefix(*it.Name, s.cfg.prefix)}
			if p := it.Properties; p != nil {
				if p.ContentLength != nil {
					o.Size = *p.ContentLength
				}
				if p.LastModified != nil {
					o.LastModified = p.LastModified.UTC()
				}
			}
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// ConsentURL is unsupported: no Azure Blob sign-in here is a delegated OAuth flow.
func (c *azureClient) ConsentURL(context.Context, string, string, string, string, map[string]string) (string, error) {
	return "", plugin.ErrUnsupported
}

// ConsentCallback is unsupported for the same reason as ConsentURL.
func (c *azureClient) ConsentCallback(context.Context, string, string, string, string, string, map[string]string) (map[string]string, error) {
	return nil, plugin.ErrUnsupported
}

// TestSteps runs the round trip the host's test panel shows: reach the
// container, write a probe, overwrite and read it back, delete it. It stops at
// the first failing step.
func (c *azureClient) TestSteps(ctx context.Context, cfg map[string]string) ([]plugin.TestStep, error) {
	s, err := c.open(cfg)
	if err != nil {
		return nil, err
	}
	var steps []plugin.TestStep
	run := func(name, okDetail string, fn func() error) bool {
		start := time.Now()
		ferr := fn()
		st := plugin.TestStep{Name: name, Status: "pass", Detail: okDetail, Latency: time.Since(start).String()}
		if ferr != nil {
			st.Status, st.Detail = "fail", sanitize(s.cfg, ferr).Error()
		}
		steps = append(steps, st)
		return ferr == nil
	}

	const probe = ".mcharbor-azure-probe"
	first, second := "mcharbor probe 1", "mcharbor probe 2 (changed)"
	_ = run("connect", "credentials accepted and container reachable", func() error { return s.probeContainer(ctx) }) &&
		run("write", "probe blob uploaded", func() error { return s.upload(ctx, probe, strings.NewReader(first)) }) &&
		run("change", "probe blob overwritten and read back", func() error {
			if err := s.upload(ctx, probe, strings.NewReader(second)); err != nil {
				return err
			}
			rc, err := s.download(ctx, probe)
			if err != nil {
				return err
			}
			b, err := io.ReadAll(io.LimitReader(rc, 1<<10))
			if cerr := rc.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return classify(s.cfg, err)
			}
			if string(b) != second {
				return fmt.Errorf("%w: probe read back differently from what was written", errIntegrity)
			}
			return nil
		}) &&
		run("delete", "probe blob removed", func() error { return s.remove(ctx, probe) })
	return steps, nil
}

// guardedHTTPClient dials like the default transport but refuses addresses
// that are never a storage endpoint, so an operator-set endpoint override
// cannot be pointed at a cloud metadata service. Loopback and private ranges
// stay allowed: Azurite and private endpoints live there.
var guardedHTTPClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, Control: refuseMetadata}).DialContext,
	ForceAttemptHTTP2:     true,
	MaxIdleConns:          20,
	IdleConnTimeout:       90 * time.Second,
	TLSHandshakeTimeout:   10 * time.Second,
	ExpectContinueTimeout: time.Second,
}}

// refuseMetadata is a net.Dialer Control hook that runs after name
// resolution, so it also catches a hostname that resolves to a refused address.
func refuseMetadata(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if refusedAddress(ap.Addr()) {
		return errDestinationRefused
	}
	return nil
}

// refusedAddress reports link-local (covers 169.254.169.254), unspecified,
// multicast and the Alibaba metadata address.
func refusedAddress(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsLinkLocalUnicast() || a.IsUnspecified() || a.IsMulticast() ||
		a == netip.MustParseAddr("100.100.100.200")
}
