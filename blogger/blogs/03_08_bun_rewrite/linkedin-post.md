Bun rewrote 535,000 lines of code in 11 days.

One engineer. 64 AI agents. $165,000 in API fees.

The results shipped to production before the public announcement. Anthropic embedded the Rust version in Claude Code, exposing millions of users to AI-generated code. No rollback reported.

The technical wins are measurable. 128 bugs vanished. Memory leaks dropped 7.5 to 11 times. Binary sizes shrank 20%. Performance gained 2 to 10%. Every test that passed in Zig passed in Rust.

But AI generated code 22 times faster than humans can review it. Six weeks after merge, 2,475 pull requests remained open. The Rust codebase contains 13,000 unsafe blocks where compiler safety guarantees are manually bypassed.

Zig's creator called it unreviewed slop. He argues the root cause was never the language. Reckless velocity and poor code reviews created the bugs. Rust's borrow checker catches symptoms, not causes.

The counter-evidence is production. Millions of users ran it. Anthropic trusted it enough to ship before Bun's public release. Tests caught 19 regressions before launch. All were fixed.

One to two months validate short-term success. Five years will reveal maintainability.

We can now generate entire production codebases faster than we can understand them. Is that progress or a new class of technical debt we have not learned to measure yet?
