use gpui::{Image, ImageFormat};
use std::sync::{Arc, OnceLock};

pub fn app_icon() -> Arc<Image> {
    static ICON: OnceLock<Arc<Image>> = OnceLock::new();
    ICON.get_or_init(|| {
        Arc::new(Image::from_bytes(
            ImageFormat::Png,
            include_bytes!("../assets/app/miyoushe.png").to_vec(),
        ))
    })
    .clone()
}

pub const GAME_CODES: [&str; 5] = ["hk4e", "hkrpg", "nap", "bh3", "hyg"];
const ICONS: [&[u8]; 5] = [
    include_bytes!("../assets/games/hk4e-icon.jpg"),
    include_bytes!("../assets/games/hkrpg-icon.jpg"),
    include_bytes!("../assets/games/nap-icon.jpg"),
    include_bytes!("../assets/games/bh3-icon.jpg"),
    include_bytes!("../assets/games/hyg-icon.jpg"),
];
const BANNERS: [&[u8]; 5] = [
    include_bytes!("../assets/games/hk4e-banner.jpg"),
    include_bytes!("../assets/games/hkrpg-banner.jpg"),
    include_bytes!("../assets/games/nap-banner.jpg"),
    include_bytes!("../assets/games/bh3-banner.jpg"),
    include_bytes!("../assets/games/hyg-banner.jpg"),
];
static ICON_IMAGES: OnceLock<[Arc<Image>; 5]> = OnceLock::new();
static BANNER_IMAGES: OnceLock<[Arc<Image>; 5]> = OnceLock::new();

pub fn icon_bytes(code: &str) -> Option<&'static [u8]> {
    GAME_CODES
        .iter()
        .position(|known| *known == code)
        .map(|index| ICONS[index])
}

pub fn image(code: &str, banner: bool) -> Option<Arc<Image>> {
    let index = GAME_CODES.iter().position(|known| *known == code)?;
    let (cache, bytes) = if banner {
        (&BANNER_IMAGES, BANNERS)
    } else {
        (&ICON_IMAGES, ICONS)
    };
    Some(
        cache.get_or_init(|| {
            bytes.map(|data| Arc::new(Image::from_bytes(ImageFormat::Jpeg, data.to_vec())))
        })[index]
            .clone(),
    )
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn official_app_icon_is_embedded_and_cached() {
        let data = include_bytes!("../assets/app/miyoushe.png");
        assert_eq!(&data[..8], &[137, 80, 78, 71, 13, 10, 26, 10]);
        assert!(Arc::ptr_eq(&app_icon(), &app_icon()));
    }
    #[test]
    fn every_configured_game_has_distinct_cached_artwork() {
        let games: serde_json::Value =
            serde_json::from_str(include_str!("../../games.example.json")).unwrap();
        for game in games.as_array().unwrap() {
            let code = game["code"].as_str().unwrap();
            let icon = image(code, false).unwrap();
            assert!(Arc::ptr_eq(&icon, &image(code, false).unwrap()));
            assert!(!Arc::ptr_eq(&icon, &image(code, true).unwrap()));
        }
        assert!(image("unknown", false).is_none());
        assert!(image("unknown", true).is_none());
    }
}
