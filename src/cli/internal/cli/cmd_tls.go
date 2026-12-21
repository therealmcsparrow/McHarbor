// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/spf13/cobra"
)

// tlsPath is the settings route family the TLS commands call.
const tlsPath = "/api/settings/tls"

// maxTLSFile bounds a certificate or key file read from disk; the server refuses more than 1 MiB.
const maxTLSFile = 1 << 20

var tlsStatusColumns = []Column{
	{Header: "Enabled", Path: "enabled"}, {Header: "Force HTTPS", Path: "forceHttps"}, {Header: "Source", Path: "certSource"},
	{Header: "Chain", Path: "chainStatus"}, {Header: "Subject", Path: "certInfo.subject"}, {Header: "Issuer", Path: "certInfo.issuer"},
	{Header: "Expires", Path: "certInfo.notAfter"}, {Header: "Fingerprint", Path: "certInfo.fingerprint"},
	{Header: "Has CA", Path: "hasCa"},
}

// readTLSFile reads a PEM, DER or PFX file whole; a file the server would refuse is refused here.
func readTLSFile(flag, path string) ([]byte, error) {
	if path == "" {
		return nil, usageError("%s is required", flag)
	}
	f, err := os.Open(path) //nolint:gosec // G304: the operator names the file on their own machine
	if err != nil {
		return nil, usageError("%s: %v", flag, err)
	}
	defer func() { warnErr(f.Close()) }()
	data, err := io.ReadAll(io.LimitReader(f, maxTLSFile+1))
	if err != nil {
		return nil, usageError("%s: %v", flag, err)
	}
	if len(data) > maxTLSFile {
		return nil, usageError("%s is larger than 1 MiB", flag)
	}
	return data, nil
}

// settingsTLSCommand builds `mcharbor tls` and its alias `mcharbor settings tls`: read and replace the
// HTTPS certificate, the case a renewal hook (certbot, cron) needs. Each call returns a fresh tree,
// because a cobra command has one parent; `tls` is reserved against plugin roots in the host list.
func settingsTLSCommand(g *globals) *cobra.Command {
	tls := &cobra.Command{
		Use:   "tls",
		Short: "Read and replace the HTTPS certificate",
		Long: "Reads the certificate McHarbor serves and replaces it through the same routes as Settings, TLS.\n" +
			"status and ca download need settings.view; upload, import and chain fix need settings.manage.",
	}
	tls.AddCommand(tlsStatusCommand(g), tlsUploadCommand(g), tlsImportCommand(g), tlsChainCommand(g), tlsCACommand(g))
	return tls
}

func tlsStatusCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "status", Short: "Show the served certificate, its chain state and expiry", Args: cobra.NoArgs,
		Long: "Chain is complete, incomplete (an intermediate is missing; run tls chain fix) or untrusted.\n" +
			"Exits 0 whatever the state; read -o json to gate a renewal script on notAfter.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runGet(cmd, "settingsGetTLS", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, tlsPath, nil, map[string]string{"Accept": jsonContent})
			}, tlsStatusColumns)
		},
	}
}

// putTLS replaces the certificate with already-split PEM text and prints the resulting status.
func putTLS(cmd *cobra.Command, g *globals, cert, chain, key string) error {
	body := map[string]string{"cert": cert, "key": key}
	if chain != "" {
		body["chain"] = chain
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encoding the certificate: %w", err)
	}
	p, err := g.printer()
	if err != nil {
		return err
	}
	if err := g.confirm(Disruptive, "replace", "the HTTPS certificate"); err != nil {
		return err
	}
	v, err := g.fetch(cmd, "settingsUpdateTLS", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawRequest(ctx, http.MethodPut, tlsPath, nil, raw)
	})
	if err != nil {
		return err
	}
	return p.Object(v, tlsStatusColumns)
}

func tlsUploadCommand(g *globals) *cobra.Command {
	var certFile, chainFile, keyFile string
	c := &cobra.Command{
		Use: "upload --cert <file> [--chain <file>] --key <file>", Short: "Replace the certificate with PEM files", Args: cobra.NoArgs,
		Long: "Sends the PEM files as they are. The server orders the chain behind the leaf and downloads a missing\n" +
			"intermediate, so --chain may be left out. Replacing the certificate is Disruptive: it asks on a terminal\n" +
			"and --yes skips the prompt.",
		Example: "  mcharbor settings tls upload --cert fullchain.pem --key privkey.pem --yes",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cert, err := readTLSFile("--cert", certFile)
			if err != nil {
				return err
			}
			key, err := readTLSFile("--key", keyFile)
			if err != nil {
				return err
			}
			var chain []byte
			if chainFile != "" {
				if chain, err = readTLSFile("--chain", chainFile); err != nil {
					return err
				}
			}
			return putTLS(cmd, g, string(cert), string(chain), string(key))
		},
	}
	c.Flags().StringVar(&certFile, "cert", "", "the leaf certificate (or a full chain) in PEM")
	c.Flags().StringVar(&chainFile, "chain", "", "the intermediates in PEM; optional")
	c.Flags().StringVar(&keyFile, "key", "", "the private key in PEM")
	return c
}

func tlsImportCommand(g *globals) *cobra.Command {
	var passwordStdin bool
	c := &cobra.Command{
		Use: "import <file>", Short: "Convert a PFX, P12, DER or PEM file on the server, then install it", Args: cobra.ExactArgs(1),
		Long: "The server splits the file into certificate, chain and key (POST /api/settings/tls/convert), then the\n" +
			"result is installed as with upload. A file without a certificate or without a key is refused before\n" +
			"anything is installed. --password-stdin reads the PFX password from the first line of stdin.",
		Example: "  mcharbor settings tls import site.pfx --password-stdin --yes < pfx-password.txt",
		RunE: func(cmd *cobra.Command, args []string) error {
			data, err := readTLSFile("<file>", args[0])
			if err != nil {
				return err
			}
			password := ""
			if passwordStdin {
				if password, err = readSecret(g, true, "PFX password: "); err != nil {
					return err
				}
			}
			raw, err := json.Marshal(map[string]string{"file": base64.StdEncoding.EncodeToString(data), "password": password})
			if err != nil {
				return fmt.Errorf("encoding the file: %w", err)
			}
			v, err := g.fetch(cmd, "settingsConvertTLS", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, tlsPath+"/convert", nil, raw)
			})
			if err != nil {
				return err
			}
			cert, chain, key := lookupString(v, "cert"), lookupString(v, "chain"), lookupString(v, "key")
			switch {
			case cert == "":
				return usageError("%s holds no certificate; nothing was installed", args[0])
			case key == "":
				return usageError("%s holds no private key; use upload with --key; nothing was installed", args[0])
			}
			return putTLS(cmd, g, cert, chain, key)
		},
	}
	c.Flags().BoolVar(&passwordStdin, "password-stdin", false, "read the PFX password from the first line of stdin")
	return c
}

func tlsChainCommand(g *globals) *cobra.Command {
	chain := &cobra.Command{Use: "chain", Short: "The served certificate's chain"}
	chain.AddCommand(&cobra.Command{
		Use: "fix", Short: "Download the intermediates the served certificate is missing", Args: cobra.NoArgs,
		Long: "Follows the certificate's issuer links and stores what it finds, so a client that trusts the root\n" +
			"can verify the chain. Reversible: the previous chain is replaced, the certificate and key are not touched.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "settingsCompleteTLSChain", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, tlsPath+"/chain/complete", nil, nil)
			})
			if err != nil {
				return err
			}
			return p.Object(v, tlsStatusColumns)
		},
	})
	return chain
}

func tlsCACommand(g *globals) *cobra.Command {
	ca := &cobra.Command{Use: "ca", Short: "McHarbor's local root certificate authority"}
	var out string
	download := &cobra.Command{
		Use: "download", Short: "Write the root CA certificate (PEM) to stdout or --out", Args: cobra.NoArgs,
		Long:    "The root a browser or host must trust to accept the self-signed chain. Compare its fingerprint with tls status.",
		Example: "  mcharbor settings tls ca download --out mcharbor-root-ca.pem",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := g.api()
			if err != nil {
				return err
			}
			ctx, cancel := g.ctx(cmd)
			defer cancel()
			resp, err := a.rawGet(ctx, tlsPath+"/ca", nil, nil)
			if err != nil || resp.StatusCode >= 400 {
				_, derr := a.do("settingsDownloadCA", resp, err)
				return derr
			}
			defer func() { warnErr(resp.Body.Close()) }()
			w := g.stdout
			if out != "" {
				f, err := os.Create(out) //nolint:gosec // G304: the operator names the file on their own machine
				if err != nil {
					return usageError("creating %s: %v", out, err)
				}
				defer func() { warnErr(f.Close()) }()
				w = f
			}
			n, err := io.Copy(w, io.LimitReader(resp.Body, maxTLSFile))
			if err != nil {
				return fmt.Errorf("writing the certificate: %w", err)
			}
			if out != "" {
				emitf(g.stderr, "wrote %d bytes to %s\n", n, out)
			}
			return nil
		},
	}
	download.Flags().StringVar(&out, "out", "", "write the certificate to this file instead of stdout")
	ca.AddCommand(download)
	return ca
}
