# Backend fixtures

Input: T3 protocol schemas and the sidebar ordering contract.
Output: small, synthetic JSON fixtures read by the backend's Go tests.
Check: `go test ./...` from `backend/` (README has the Docker command).

- `orderkey.json`: existing sidebar order-key vectors (`orderkey_test.go`).
- `v2-shell.json`: v2 shell states, pending markers and settled/archive filtering.
- `v2-thread.json`: v2 projection with visible/inherited messages, a running turn,
  held queue entry, tool activity and pending/resolved/expired/unavailable requests.

The v2 shapes follow T3 0.1.2's `OrchestrationV2` schemas, bundled in
`client/assets/utils-BBD4QrsS.js` and its server executable. Text and IDs are
invented; no bearer tokens, account identities or captured private conversations.
Keep only fields needed for a behavior test. `../protocol_v2_test.go` checks the
adapter plus HTTP/WebSocket transport, including unchanged v1 commands and usage.
