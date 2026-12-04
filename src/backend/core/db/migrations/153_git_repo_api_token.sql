-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE git_repos ADD COLUMN api_token TEXT NOT NULL DEFAULT '';
ALTER TABLE git_repos ADD COLUMN api_token_secret_id TEXT REFERENCES secrets(id);
ALTER TABLE git_repos ADD COLUMN ssh_passphrase TEXT NOT NULL DEFAULT '';
ALTER TABLE git_repos ADD COLUMN ssh_passphrase_secret_id TEXT REFERENCES secrets(id);
CREATE INDEX IF NOT EXISTS idx_git_repos_api_token_secret_id ON git_repos(api_token_secret_id);
CREATE INDEX IF NOT EXISTS idx_git_repos_ssh_passphrase_secret_id ON git_repos(ssh_passphrase_secret_id);
