# Test data

`taffy.zip` holds 6,352 unmodified layout fixtures from [Taffy](https://github.com/DioxusLabs/taffy) commit [`d0ab9cf`](https://github.com/DioxusLabs/taffy/tree/d0ab9cf7344d702d2d24774d31e5237bde989c14/tests/xml), under the [MIT license](../../../third_party/licenses/taffy/LICENSE).

They come from `tests/xml`. 448 fixtures are left out because `internal/layout` does not support what they use:

- 224 with `float` or `clear`, which GPUI does not enable
- 136 with `flex-wrap: balance` or `flex-line-count`, which GPUI does not enable
- 44 with named grid lines or areas, which GPUI does not use
- 24 with `display: flow-root`
- 20 with `text-align`
