// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

// Route is one hostname-to-container mapping on an environment's ingress controller.
// AuthHash is a bcrypt hash and is never serialised to a client.
type Route struct {
	ID            string   `json:"id"`
	EnvironmentID string   `json:"environmentId"`
	Host          string   `json:"host"`
	PathPrefix    string   `json:"pathPrefix"`
	StripPrefix   bool     `json:"stripPrefix"`
	Target        string   `json:"target"`
	Port          int      `json:"port"`
	RedirectHTTPS bool     `json:"redirectHttps"`
	AuthUser      string   `json:"authUser"`
	HasAuth       bool     `json:"hasAuth"`
	AllowIPs      []string `json:"allowIps"`
	LastError     string   `json:"lastError"`
	// ManagedBy names what created the route for its own purposes; only that owner may release it.
	ManagedBy string `json:"managedBy"`
	// SleepProject names the compose project whose sleep parked this route behind the host's wake
	// handler; empty when the route proxies straight through. WakeURL is where the proxy asks the host
	// to wake the project and WakeToken the bearer value it sends there, which never leaves the plugin.
	SleepProject string `json:"sleepProject"`
	Sleeping     bool   `json:"sleeping"`
	WakeURL      string `json:"-"`
	WakeToken    string `json:"-"`
	// WAFMode is off, detect or block; it is changed only through the firewall route, never by an edit.
	WAFMode WAFMode `json:"wafMode"`
	// PrefixConflict marks a route whose prefix tied an older route on its host when the unique key was
	// introduced; Caddy serves only the older one, so this one needs a new prefix or to be deleted.
	PrefixConflict bool   `json:"prefixConflict"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
	AuthHash       string `json:"-"`
	// Cert is filled from the controller's certificate storage on list.
	Cert *CertInfo `json:"cert,omitempty"`
}

// RouteInput is the writable part of a Route. Password is plaintext on the wire
// once, is hashed immediately, and is empty on edit to keep the stored hash.
type RouteInput struct {
	Host          string   `json:"host"`
	PathPrefix    string   `json:"pathPrefix"`
	StripPrefix   bool     `json:"stripPrefix"`
	Target        string   `json:"target"`
	Port          int      `json:"port"`
	RedirectHTTPS *bool    `json:"redirectHttps"`
	AuthUser      string   `json:"authUser"`
	Password      string   `json:"password"`
	ClearAuth     bool     `json:"clearAuth"`
	AllowIPs      []string `json:"allowIps"`
}

// Controller is the persisted settings of one environment's ingress controller.
type Controller struct {
	ID            string
	EnvironmentID string
	AcmeEmail     string
	Image         string
	LastError     string
	LastGood      string
}

// ControllerStatus is what the page shows: persisted settings plus the live container.
type ControllerStatus struct {
	Installed  bool   `json:"installed"`
	Running    bool   `json:"running"`
	State      string `json:"state"`
	Image      string `json:"image"`
	AcmeEmail  string `json:"acmeEmail"`
	LastError  string `json:"lastError"`
	Container  string `json:"container"`
	Network    string `json:"network"`
	StartedAt  string `json:"startedAt"`
	RouteCount int    `json:"routeCount"`
	// UpgradeAvailable is set when the installed controller runs an image other than the one it should:
	// the stock pin, or the WAF pin once the firewall has been enabled on the environment.
	UpgradeAvailable bool `json:"upgradeAvailable"`
}

// CertInfo is one hostname's certificate as Caddy stored it.
type CertInfo struct {
	Host      string `json:"host"`
	NotAfter  string `json:"notAfter"`
	NotBefore string `json:"notBefore"`
	Issuer    string `json:"issuer"`
	DaysLeft  int    `json:"daysLeft"`
}

// InstallRequest carries the operator's ACME contact.
type InstallRequest struct {
	AcmeEmail string `json:"acmeEmail"`
}

// PortHolder names a container already publishing a port the controller needs.
type PortHolder struct {
	Container string `json:"container"`
	Port      int    `json:"port"`
}
