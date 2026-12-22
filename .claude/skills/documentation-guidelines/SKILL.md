---
name: documentation-guidelines
description: "Writing guidelines for text read by people who did not see the working conversation: specifications, READMEs, rule and skill files, PR descriptions, commit messages, review replies, and code comments. Use when writing or substantially rewriting any of these, in Japanese or English."
---

# Documentation Guidelines

The reader of a document, a PR description, or a comment was not in the conversation that produced it. They open it later, usually between other tasks, and have only the page. Write to these guidelines from the first sentence; a text written without them and revised afterwards keeps most of its problems.

1. **Describe the subject.** A specification describes the flow. A code comment describes the code as it stands. A commit message and a PR description describe the diff and the reason for it. The request that started the work, the options that were dropped, earlier drafts, and corrections made along the way stay in the conversation. Include one of them only when the reader needs it to use the result, such as a rejected approach a reviewer would otherwise suggest again.

2. **Make each sentence understandable where it stands.** Name things by what they are: the file, the type, the endpoint, the column. Labels coined during the work (「案B」「新方式」, "the v2 flow", "the fix above") mean nothing to someone who was not there. Define a term at its first use when the reader may not know it. Write 「一覧 API がアーカイブ済みの行も返すようにした」, and leave out 「先ほどの問題を修正」.

3. **Say what a thing is or does.** Framing by contrast (「X ではなく Y」「単なる X ではない」, "not X but Y", "rather than X") puts X in front of a reader who usually never had it in mind. Keep the contrast when the reader would otherwise assume X.

4. **Write full sentences.** Arrow chains (「A → B → C」), 体言止め in a row, and keyword fragments read as the writer's notes. Write the relation out: 「A が完了すると B を呼び、その結果を C に渡す」. Use a list for parallel, separate items, a table for attributes compared across items, and prose for reasoning, because the connecting words are where the reasoning is.

5. **Let formatting carry meaning.** Bold marks a term being defined or the one point a reader must not miss; a page with bold in every line has no emphasis left. A heading says what its section contains. Keep code identifiers in backticks and unchanged.

6. **Follow a specified format exactly.** When a rule or template fixes the structure, use its top-level sections and add no others; subsections that the template's own examples show are part of the format. `rules/specification.md` fixes it for `docs/specifications/`, and `create-pull-request` fixes it for PR bodies.

7. **Keep one name per concept and one register.** A concept that is 「組織」 in one paragraph stays 「組織」 in the next. Japanese body text stays in one style (です・ます or である) throughout. In Japanese text, use the Japanese word where one exists (「更新する」 for "update") and the code identifier where the reader will search for it.

8. **Lead with what the reader needs and stop when it is said.** Put first what changes for them or what they have to do. Leave out restatements of the request and closing summaries that repeat the body.

9. **Treat examples from the requester as guidance.** They show the audience, tone, and level of detail wanted. They go into the text only when the text needs them.

Before finishing, read the text once as the person who will open only this file.
