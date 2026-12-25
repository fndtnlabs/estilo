# Notices

estilo's tests use material from these projects. Each folder holds the project's license in `LICENSE`.

| Material | Where | Source and pin | License |
| --- | --- | --- | --- |
| The syntax fixtures of css-parsing-tests, copied unchanged | `testdata/conformance/cssparsing` | [SimonSapin/css-parsing-tests](https://github.com/SimonSapin/css-parsing-tests) at commit `203ce36bffd617db7f118c551e32794561fb273d` | CC0 1.0 |
| The cases of css-tokenizer-tests, converted to `cases.jsonl` | `testdata/conformance/csstokenizer` | [`@rmenke/css-tokenizer-tests`](https://www.npmjs.com/package/@rmenke/css-tokenizer-tests) 1.4.0, from [romainmenke/css-tokenizer-tests](https://github.com/romainmenke/css-tokenizer-tests) at commit `79fb2f7d6ef3315a0eedad24414c39a7dd6cc401`; `LICENSE` from commit `0db1d128d02f0e3e38c9271f377eb8d70f280813`, because the package ships none | MIT, Copyright 2026 Romain Menke |
| The specs of Sass, with the verdicts of Dart Sass in `accept.jsonl` and `reject.jsonl` | `testdata/conformance/sassspec` | [sass/sass-spec](https://github.com/sass/sass-spec) at commit `14072299837bd24f64a7a9c210f3350e2906c142`, which has no current tag, run through [`sass`](https://www.npmjs.com/package/sass) 1.108.2 and [`sass-parser`](https://www.npmjs.com/package/sass-parser) 0.5.6 | MIT, Copyright 2007-2014 The Sass Authors |
