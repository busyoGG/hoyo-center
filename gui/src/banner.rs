//! Background-colored corner masks give the banner a real n=4 superellipse
//! silhouette at the top. Leave the fading bottom edge unmasked so it blends
//! naturally into the page and title area.
use gpui::{IntoElement, PathBuilder, Styled, canvas, point, px, rgb};

pub(crate) const CORNER_EXTENT: f32 = 24.;
pub(crate) const PANEL_CORNER_EXTENT: f32 = 48.;
const SEGMENTS: usize = 96;

fn corner_curve(extent: f32) -> Vec<(f32, f32)> {
    (0..=SEGMENTS)
        .map(|i| {
            if i == 0 {
                return (extent, 0.);
            }
            if i == SEGMENTS {
                return (0., extent);
            }
            let angle = i as f32 / SEGMENTS as f32 * std::f32::consts::FRAC_PI_2;
            // |(x-r)/r|^4 + |(y-r)/r|^4 = 1, not a circular arc.
            (
                extent * (1. - angle.sin().sqrt()),
                extent * (1. - angle.cos().sqrt()),
            )
        })
        .collect()
}

pub fn corner_mask(background: u32) -> impl IntoElement {
    mask(background, CORNER_EXTENT, false)
}

// GPUI overflow masks are rectangular. Keep this overlay outside the scroll
// container so all four panel corners stay covered while content moves.
pub fn panel_corner_mask(background: u32) -> impl IntoElement {
    mask(background, PANEL_CORNER_EXTENT, true)
}

fn mask(background: u32, radius: f32, all_corners: bool) -> impl IntoElement {
    canvas(
        |_, _, _| (),
        move |bounds, _, window, _| {
            let width = f32::from(bounds.size.width);
            let height = f32::from(bounds.size.height);
            let extent = radius.min(width / 2.).min(height / 2.);
            if extent <= 0. {
                return;
            }
            let curve = corner_curve(extent);
            for (right, bottom) in [(false, false), (true, false), (false, true), (true, true)] {
                if bottom && !all_corners {
                    continue;
                }
                let transform = |x, y| {
                    bounds.origin
                        + point(
                            px(if right { width - x } else { x }),
                            px(if bottom { height - y } else { y }),
                        )
                };
                let mut path = PathBuilder::fill();
                path.move_to(transform(0., 0.));
                for &(x, y) in &curve {
                    path.line_to(transform(x, y));
                }
                path.close();
                if let Ok(path) = path.build() {
                    window.paint_path(path, rgb(background));
                }
            }
        },
    )
    .absolute()
    .top_0()
    .left_0()
    .size_full()
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn corner_is_fourth_power_superellipse_not_circle() {
        let r = CORNER_EXTENT;
        let curve = corner_curve(r);
        assert_eq!(curve.first(), Some(&(r, 0.)));
        assert_eq!(curve.last(), Some(&(0., r)));
        for &(x, y) in &curve {
            assert!(x >= 0. && x <= r && y >= 0. && y <= r);
            let implicit = ((r - x) / r).powi(4) + ((r - y) / r).powi(4);
            assert!((implicit - 1.).abs() < 0.00001);
        }
        for pair in curve.windows(2) {
            assert!(pair[0].0 >= pair[1].0 && pair[0].1 <= pair[1].1);
        }
        let (x, y) = curve[SEGMENTS / 2];
        assert!((x - y).abs() < 0.00001);
        assert!((x / r - (1. - 2_f32.powf(-0.25))).abs() < 0.00001);
        assert!((x / r - (1. - 2_f32.sqrt() / 2.)).abs() > 0.1);
    }
    #[test]
    fn extent_scales_without_invalid_coordinates() {
        for extent in [0., 0.5, 12., 40., 72.] {
            assert!(
                corner_curve(extent)
                    .iter()
                    .all(|(x, y)| x.is_finite() && y.is_finite() && *x >= 0. && *y >= 0.)
            );
        }
    }
}
