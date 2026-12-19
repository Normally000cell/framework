# CHANGELOG

## v0.4.0
- Removed templates/ entirely. Notes and comments have no skeleton files;
  constraints live in skill_compress.md and Preface.md only.
- README: dropped "templates" from the one-line description.

## v0.3.0
- Skills rewritten in English (skill_review / skill_compress / skill_recommend)
- Tool messages switched to English output for consistency

## v0.2.0
- Language convention: Notes/Comments English, Preface/Meta mixed, writings English only
- note/comment templates turned into optional skeletons, no mandatory fields
- Zhihu publishing: English goes into writings, Chinese stays on Zhihu and is not committed

## v0.1.0
- Initial architecture: structure-theme folders, subjects as multi-value tags
- Comments overview layer (one-way: comment -> note)
- Compress system (missing-layer first)
- Tri-state annotation + convergence criterion in skill_review
- Tool: single-file Go + PowerShell version