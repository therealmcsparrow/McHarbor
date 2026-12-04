# Freshservice: Troubleshooting

| Symptom | Usual cause | Fix |
|---|---|---|
| Test fails with "the helpdesk URL must be an absolute https:// URL" | The URL is `http://`, has no host, or carries credentials, a query or a fragment | Use the plain `https://` address of the account. |
| Test or a ticket fails with "Freshservice rejected the API key" | The key is wrong, revoked, or the agent's role cannot create and edit tickets | Copy the key again from the agent's profile, and check the role. |
| Test fails with "Freshservice answered with a redirect" | The URL forwards elsewhere, such as a bare domain to a custom domain | Set the helpdesk URL to the final address. Redirects are never followed. |
| Test or Open fails with a message mentioning `correlation_mode` | The account answered 400 to the dedup filter, usually because `tag` is not a filterable field | Add a single-line text ticket field, set **Custom field name** to it and **Correlation** to *Custom ticket field*. Open never creates a ticket after a failed search. |
| Test fails with "the custom ticket field … does not exist" | The name in **Custom field name** is not a ticket field | Create the field, or fix the name. Freshservice may append an account suffix to the stored name; the plugin accepts that. |
| Test or a resolve names `custom_fields.…` as rejected | A field is *Required when resolving* and **Extra fields on resolve** does not carry it | Add it to **Extra fields on resolve**. The recovery note was already written before the status change failed. |
| Test fails on `resolve_fields` | Not a JSON object, or it contains `status`, `tags` or `id` | Fix the JSON. `status` is set by the plugin and `tags` would replace the correlation tag. |
| Test fails on `severity_map` | Unknown severity key, or priority outside 1 to 4, urgency or impact outside 1 to 3 | Fix the JSON. |
| A ticket appears with an unknown requester | Freshservice creates the requester from **Requester email** when it does not exist | Expected. Create the requester first if you want it to carry a department or location. |
| Ticket shows **Pending** or retries | Freshservice answered 429 or 5xx, or could not be reached | Nothing to do: the outbox retries with backoff, honouring `Retry-After`. |
| Polling returns fewer tickets than expected | The account's rate budget ran low (`X-RateLimit-Remaining` below 10), so the poll stopped early | Raise **Poll interval**, or set up the webhook. The limit is shared with every integration on the account. |
| A custom status reads as Acknowledged | Any custom status id is treated as a person having touched the ticket | List ids that mean cancelled under **Custom status IDs meaning cancelled**. |
| Every webhook delivery is refused with 401 | The password in the Trigger Webhook action is not the channel's secret, the user name is not `mcharbor`, or the inbound URL was rotated | Update the action's authentication after a rotation. |
| Webhook deliveries succeed but nothing changes | The body lacks `ticket_id` or `status`, the status text is not Open, Pending, Resolved, Closed or a number, or the tags do not include `mcharbor` | Use the advanced content from the setup guide. |
| Two tickets for one alert | The first was resolved outside the **Reopen window**, or the tag filter missed it | Expected after a recovery. A retried open of the same firing never duplicates. |
