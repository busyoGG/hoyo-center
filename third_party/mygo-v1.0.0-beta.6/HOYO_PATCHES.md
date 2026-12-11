# Hoyo Center MyGo patch

This directory contains the build dependencies of MyGo v1.0.0-beta.6.
Hoyo Center uses it through the replacement in the root go.mod.

The patch restores the former theme's 3.5-exponent superellipse corners on
Linux, including fitted radii, border insets, clipping, and circular controls.
The Linux Vulkan, OpenGL, and software renderers share that geometry. Larger
GPU shapes use the existing corner splitting optimization.

Default buttons use a 14-DIP radius to match the application's theme. Buttons
with an explicit radius keep their own setting.

The theme reveal captures the old and new scenes once, then composites the
two cached textures through an expanding circular clip. The frame scheduler
continues presenting the reveal without repainting an otherwise static UI.

After changing the Vulkan shader, regenerate its embedded modules with:

```sh
cd third_party/mygo-v1.0.0-beta.6
go generate ./internal/gpu/vulkan
```

This requires glslangValidator. The original license is retained in LICENSE.
