// Based on the Go binary starter for gh-flarebyte v0.31.0.
package ghflarebyte

project: {
  org: "flarebyte"
  repo: "gh-ludex"
}

sync: { mode: "push" }

repository: {
  description: "Session telemetry for Codex CLI"
  defaultBranch: "main"
  visibility: "public"
  homepage: "https://github.com/flarebyte/gh-ludex"
  template: false
  branchProtection: {
    enabled: true
    allowAdminCIBypass: false
  }
  features: {
    mergeCommit: false
    rebaseMerge: false
    squashMerge: true
    deleteBranchOnMerge: true
  }
  topics: ["flarebyte-tooling", "status-design"]
  labels: [
    {name: "bug", color: "d73a4a", description: "Something isn't working"},
    {name: "documentation", color: "0075ca", description: "Improvements or additions to documentation"},
    {name: "duplicate", color: "cfd3d7", description: "This issue or pull request already exists"},
    {name: "enhancement", color: "a2eeef", description: "New feature or request"},
    {name: "good first issue", color: "7057ff", description: "Good for newcomers"},
    {name: "help wanted", color: "008672", description: "Extra attention is needed"},
    {name: "invalid", color: "e4e669", description: "This doesn't seem right"},
    {name: "question", color: "d876e3", description: "Further information is requested"},
    {name: "wontfix", color: "ffffff", description: "This will not be worked on"},
  ]
}

devOutput: { color: "auto", style: "summary", showPassed: false }

build: {
  language: "go"
  mode: "binary"
  // The default entry point is ./cmd/gh-ludex, pending implementation.
  outputDir: "build"
  checksumFile: "build/checksums.txt"
  targets: ["linux-amd64", "darwin-arm64"]
}

release: {
  // The Go binary starter's version file is pending implementation.
  versionSource: "main.project.yaml"
  tagPrefix: "v"
  notesMode: "generate-notes"
  includeArtifacts: true
  artifactDir: "build"
  includeChecksums: true
}
