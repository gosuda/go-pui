# Test data

`taffy.zip` holds 2,624 unmodified layout fixtures from [Taffy](https://github.com/DioxusLabs/taffy) commit [`d0ab9cf`](https://github.com/DioxusLabs/taffy/tree/d0ab9cf7344d702d2d24774d31e5237bde989c14/tests/xml), under the [MIT license](../../../third_party/licenses/taffy/LICENSE).

They come from `tests/xml/contain`, `tests/xml/flex` and `tests/xml/leaf`. Two groups are left out because `internal/layout` does not support what they test:

- 132 fixtures with a `display` other than `flex` or `none`
- 136 fixtures with `flex-wrap: balance` or `flex-line-count`, which GPUI does not enable
