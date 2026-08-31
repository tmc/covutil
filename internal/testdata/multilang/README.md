# Multilang Fixture

This fixture is used by `synthetic` tests to prove static, line-granular
synthetic coverage parsing across Go, scripttest, JavaScript, TypeScript,
Python, and Bash.

`script/workflow.txtar` is an orchestrated workflow: it builds and runs the Go
fixture, then invokes Bash and Python files embedded inside the txtar archive.
The fixture also includes standalone Bash and Python files to prove both
standalone and embedded source artifacts resolve to source ranges. The
JavaScript and TypeScript files represent client-side static surfaces in the
same workflow.

The files are parsed only; the test does not require node, npm, Python packages,
browser automation, network, or external services. Synthetic coverage records
coverable lines, not expression- or branch-level coverage within a line.
