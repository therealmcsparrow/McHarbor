# Backend Action

- Action key: `generate-sbom`
- Dispatcher: `ExecuteNode` in `src/backend/modules/workflows/service.go` -> `executeGenerateSBOM` in `sbom_runtime.go`
- Frontend node key: `generate-sbom`
- Category: `action`
- Input ports: `input`
- Output ports: `output`, `error`

The adapter behind `SBOMGenerator` is `NewWorkflowSBOM` in `src/backend/internal/bootstrap/workflow_sbom.go`, wired from `main.go`.
