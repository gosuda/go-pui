# Test data

`taffy.zip` holds 3,856 unmodified layout fixtures from [Taffy](https://github.com/DioxusLabs/taffy) commit [`d0ab9cf`](https://github.com/DioxusLabs/taffy/tree/d0ab9cf7344d702d2d24774d31e5237bde989c14/tests/xml), under the [MIT license](../../../third_party/licenses/taffy/LICENSE).

They come from `block`, `blockflex`, `contain`, `flex` and `leaf` in `tests/xml`. 244 fixtures in those directories are left out because `internal/layout` does not support what they use:

- 136 with `flex-wrap: balance` or `flex-line-count`, which GPUI does not enable
- 36 with `float` or `clear`, which GPUI does not enable
- 36 with `display: grid`
- 12 with `display: flow-root`
- 20 with `text-align`
- 4 with `justify-items`
