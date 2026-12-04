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
  topics: ["flarebyte-tooling", "status-in-development"]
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

devOutput: { color: "auto", style: "summary", showPassed: true }

e2e: {
  runtime: "python3"
  root: "e2e"
}

coverage: {
  min: 95
  enforceMin: true
}

build: {
  language: "go"
  mode: "binary"
  mainPackage: "./cmd/gh-ludex"
  outputDir: "build"
  checksumFile: "build/checksums.txt"
  artifactTargetSuffix: true
  targets: ["linux-amd64", "darwin-arm64"]
}

release: {
  versionSource: "main.project.yaml"
  tagPrefix: "v"
  notesMode: "generate-notes"
  includeArtifacts: true
  artifactDir: "build"
  includeChecksums: true
}
