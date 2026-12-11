package flyb

source: "gh-ludex"
name:   "gh-ludex"
modules: ["cli", "commands", "files", "sessions", "tokens"]

reports: [{
	title:       "gh ludex Design"
	filepath:    "../design/gh-ludex.md"
	description: "Current specification for the Codex CLI session telemetry extension."
	sections: [{
		title: "Behavior and responsibilities"
		sections: [{
			title: "Introduction"
			notes: ["ludex.overview"]
		}, {
			title: "Specification"
			notes: ["ludex.spec"]

		}, {
			title: "Functional responsibilities"
			notes: ["ludex.responsibilities"]
		}, {
			title: "Responsibility analysis"
			notes: ["ludex.responsibility-findings"]
		}]
	}, {
		title: "Verification and examples"
		sections: [{
			title: "CLI command and flag examples"
			notes: ["ludex.cli-examples"]
		}, {
			title: "Report schemas"
			notes: ["ludex.report-types"]
		}, {
			title: "Token report"
			notes: ["ludex.example"]
		}, {
			title: "Acceptance scenarios"
			notes: ["ludex.acceptance"]
		}, {
			title: "Concept registry"
			notes: ["ludex.concepts"]
		}, {
			title: "File activity report"
			notes: ["ludex.files-example"]
		}, {
			title: "Command execution report"
			notes: ["ludex.commands-example"]
		}, {
			title: "Document audit log"
			notes: ["ludex.document-audit-example"]
		}]
	}]
}]

notes: [
	{
		name:      "ludex.document-audit-example"
		title:     "Example Document Audit CSV"
		filepath:  "examples/document-audit.csv"
		arguments: ["format-csv=raw"]
		labels:    ["csv", "example"]
	},
	{
		name:      "ludex.cli-examples"
		title:     "CLI Command and Flag Examples"
		filepath:  "examples/cli-examples.csv"
		arguments: ["format-csv=table"]
		labels: ["csv", "example"]
	},
	{
		name:      "ludex.responsibility-findings"
		title:     "Overlaps, Dependencies and Gaps"
		filepath:  "examples/responsibility-findings.csv"
		arguments: ["format-csv=table"]
		labels: ["csv"]
	},
	{
		name:      "ludex.responsibilities"
		title:     "Functional Responsibilities"
		filepath:  "examples/responsibilities.csv"
		arguments: ["format-csv=table"]
		labels: ["csv"]
	},
	{
		name:     "ludex.report-types"
		title:    "Shared Report Types"
		filepath: "examples/report-types.ts"
		labels: ["schema", "typescript"]
	},
	{
		name:     "ludex.commands-example"
		title:    "Proposed Command Execution Report Example"
		filepath: "examples/command-report.ts"
		labels: ["example", "typescript"]
	},
	{
		name:      "ludex.acceptance"
		title:     "Acceptance Scenarios"
		filepath:  "examples/acceptance.csv"
		arguments: ["format-csv=table"]
		labels: ["csv"]
	},
	{
		name:      "ludex.concepts"
		title:     "Concept Registry"
		filepath:  "examples/concepts.csv"
		arguments: ["format-csv=table"]
		labels: ["concept", "csv"]
	},
	{
		name:     "ludex.example"
		title:    "Proposed Token Report Example"
		filepath: "examples/token-report.ts"
		labels: ["example", "typescript"]
	},
	{
		name:     "ludex.files-example"
		title:    "Proposed File Activity Report Example"
		filepath: "examples/file-report.ts"
		labels: ["example", "typescript"]
	},
	{
		name:  "ludex.overview"
		title: "Scope"
		markdown: """
			`gh ludex` is a GitHub CLI extension for inspecting locally persisted Codex CLI session telemetry. The first command reports input and output token use for one selected recent project session. The second reports observed file activity. The third reports recorded command executions and how much of their output reached the model. Each report covers one selected recent project session. The audit command checks local Codex and project session availability. Reports preserve usable observations and show warnings in their output when history is incomplete.

			Specification rows distinguish agreed behavior, proposals, observed Codex fields and the chart dependency review. The TypeScript examples illustrate proposed JSON shapes for a Go implementation.

			[Codex App Server thread listing](https://learn.chatgpt.com/docs/app-server#list-threads-with-pagination--filters)
			"""
		labels: ["overview"]
	},
	{
		name:      "ludex.spec"
		title:     "Specification"
		filepath:  "examples/spec.csv"
		arguments: ["format-csv=table"]
		labels: ["csv"]
	},
]

relationships: [{
	from:  "ludex.spec"
	to:    "ludex.commands-example"
	label: "illustrated_by"
}, {
	from:  "ludex.spec"
	to:    "ludex.acceptance"
	label: "verified_by"
}, {
	from:  "ludex.spec"
	to:    "ludex.example"
	label: "illustrated_by"
}, {
	from:  "ludex.spec"
	to:    "ludex.files-example"
	label: "illustrated_by"
}]

argumentRegistry: {
	version: "1"
	arguments: [{
		name:          "format-csv"
		valueType:     "enum"
		scopes: ["note"]
		allowedValues: ["table", "raw"]
	}]
}
