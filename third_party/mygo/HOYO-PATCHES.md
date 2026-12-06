# Hoyo Center UI patch

Source: github.com/egoist/mygo v0.0.0-20261204000232-e577a4d76f94.
Local module used by the root go.mod replace. License retained. Development
docs, examples, benchmarks and upstream tests are omitted; runtime source and
embedded assets are retained.

- ui/superellipse.go: shared n=3.5 outline (softened from n=4), reusable ui.Superellipse container,
  cached path masks for backgrounds/images/clips, matching border rings.
- Theme.SuperellipseCorners opts widgets into this cross-platform geometry.
- Conventional widget radii enlarge by 1.5 before fitting to the box; literal
  SuperellipseRect.Extents stay literal. Deliberately circular widgets stay round.
- ui/transform.go routes painting and clipped hit testing through this shape.

Hoyo Center enables the theme flag in internal/desktop/style.go.
