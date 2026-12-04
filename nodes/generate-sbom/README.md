# Generate SBOM

Generate and store a software bill of materials for a container image

## What This Node Does

Generates an SBOM for the image on the chosen environment through the first enabled scanner that can produce the format, and stores it by image digest. Generating again replaces the earlier document of the same format.

## Port Behavior

- Input `input`: Receives the incoming msg on this port.
- Output `output`: `msg.payload` carries `id`, `imageDigest`, `image`, `format`, `scanner` and `packageCount`.
- Output `error`: No SBOM generator, no capable scanner, or the generation failed; `msg.payload.error` says which.

## Configuration Guide

- `Environment` (environment-select, required)
- `Image` (image-select, custom value allowed, required)
- `Format` (select) - `cyclonedx` (default) or `spdx`

## Backend Binding

Bound to the workflow action key `generate-sbom` in `src/backend/modules/workflows/service.go`.
Category: `action`.
