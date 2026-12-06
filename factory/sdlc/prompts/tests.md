Read AGENTS.md and the spec I name. Write FAILING tests only, derived from the acceptance criteria.
- Every AC gets at least one test; put the AC id in the test name.
- Include edge and negative cases from the Constraints section.
- Do not write implementation. Do not mock the unit under test.
- Run `make test` and confirm each new test fails for the RIGHT reason (missing behaviour, not a compile typo).
Stop after that. A human reviews the tests, then runs `scripts/test-lock.sh lock`.
