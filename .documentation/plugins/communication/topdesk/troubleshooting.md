# TOPdesk: Troubleshooting

| Symptom | Usual cause | Fix |
|---|---|---|
| Test fails with "the TOPdesk URL must be an absolute https:// URL" | The URL is `http://`, has no host, or carries credentials, a query or a fragment | Use the plain `https://` address you open TOPdesk on. |
| Test or an incident fails with "TOPdesk rejected the API account" (401 or 403) | Wrong login name or token, an expired token, or a permission group without REST API read and incident edit | Create a new application token and check the permission group. |
| Test fails with "TOPdesk answered with a redirect" | The URL forwards elsewhere | Set the URL to the final address. Redirects are never followed. |
| Test fails with "the configured closure code … does not exist" (or processing status, entry type, call type, category, subcategory, impact, urgency, priority) | The name differs from TOPdesk's, often because the tenant uses Dutch names | Copy the name from TOPdesk. Case does not matter. |
| Test fails with "the operator group ID was not found" | The UUID is wrong or the API account cannot see that group | Use the group's UUID and link the group to the API account. |
| Open fails with "TOPdesk could not find a referenced item" | TOPdesk answers 404 when a referenced id or name does not exist | Run Test; it names the field. |
| Open fails with a message about `briefDescription` or `externalNumber` | A tenant rule rejected the value | McHarbor already cuts the description to 80 characters and keeps the external number at 60; read the message for the rule. |
| Open fails because the caller is rejected | The caller e-mail has no person with the Caller checkbox | Tick the checkbox on the person card, or clear **Caller e-mail**. |
| A second incident appears after a recovery | The first one closed outside the **Reopen window** | Expected. Raise the window, up to 1440 minutes. |
| Resolve fails but the incident looks open | The tenant makes a closure code or processing status mandatory | Set **Closure code** and **Processing status on resolve**. |
| Webhook deliveries are refused with 401 | The `X-McHarbor-Secret` header is missing or stale after a rotation | Update the HTTP step after rotating the inbound URL. |
| Webhook deliveries succeed but nothing changes | The body lacks `number`, or the number is not a valid incident number | Use the body from the setup guide. |
| An incident reads Open although a person owns it | The operator is still the operator group | Expected: only a person counts as acknowledging. Use **Acknowledged processing status** if your desk works by status. |
| Duplicate incidents while an alert keeps firing | The tenant rejects FIQL on `externalNumber` (a 400), so McHarbor matches client-side on the 200 most recent open incidents, and the matching one is older | Keep the open list short, or upgrade TOPdesk to a release with FIQL support. |
| Incident shows Pending or retries | TOPdesk answered 429 or 5xx, or could not be reached | Nothing to do: the outbox retries with backoff, honouring `Retry-After`. |
