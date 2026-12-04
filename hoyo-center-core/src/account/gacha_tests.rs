use super::*;
use std::{
    io::{Read, Write},
    net::TcpListener,
    thread,
};

#[tokio::test]
async fn app_qr_stoken_and_both_game_authkeys_stay_in_their_own_requests() {
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    let base = format!("http://{}", listener.local_addr().unwrap());
    let thread = thread::spawn(move || {
        for i in 0..12 {
            let (mut stream, _) = listener.accept().unwrap();
            stream
                .set_read_timeout(Some(std::time::Duration::from_secs(3)))
                .unwrap();
            let mut bytes = Vec::new();
            let mut buf = [0; 4096];
            loop {
                let n = stream.read(&mut buf).unwrap();
                if n == 0 {
                    break;
                }
                bytes.extend_from_slice(&buf[..n]);
                if let Some(end) = bytes.windows(4).position(|w| w == b"\r\n\r\n") {
                    let head = String::from_utf8_lossy(&bytes[..end]);
                    let len = head
                        .lines()
                        .find_map(|line| {
                            line.to_lowercase()
                                .strip_prefix("content-length:")
                                .and_then(|s| s.trim().parse::<usize>().ok())
                        })
                        .unwrap_or(0);
                    if bytes.len() >= end + 4 + len {
                        break;
                    }
                }
            }
            let request = String::from_utf8(bytes).unwrap();
            let first = request.lines().next().unwrap();
            let body = request.split("\r\n\r\n").nth(1).unwrap_or("");
            let data = match i {
                0 => {
                    assert!(first.starts_with("POST /account/ma-cn-passport/app/createQRLogin "));
                    assert!(!request.contains("cookie:"));
                    json!({"url":"https://user.mihoyo.com/login-platform/mobile.html?token_types=1","ticket":"test"})
                }
                1 => {
                    assert!(
                        first.starts_with("POST /account/ma-cn-passport/app/queryQRLoginStatus ")
                    );
                    json!({"status":"Confirmed","tokens":[{"token_type":4,"token":"cookie-is-not-stoken"},{"token_type":1,"token":"session-secret"}],"user_info":{"aid":"123","mid":"mid123"}})
                }
                2 => {
                    assert!(first.starts_with("GET /binding/api/getUserGameRolesByStoken "));
                    json!({"list":[{"game_biz":"hk4e_cn","game_uid":"100","region":"cn_gf01"},{"game_biz":"hkrpg_cn","game_uid":"200","region":"prod_gf_cn"},{"game_biz":"nap_cn","game_uid":"300","region":"prod_gf_cn"}]})
                }
                3 | 5 => {
                    assert!(first.starts_with("POST /binding/api/genAuthKey "));
                    let v: Value = serde_json::from_str(body).unwrap();
                    assert_eq!(v["auth_appid"], "webview_gacha");
                    assert_eq!(v["game_biz"], if i == 3 { "hk4e_cn" } else { "hkrpg_cn" });
                    json!({"authkey":if i==3 {"key%2Bwith%2Fslash%3D"} else {"key+with/slash="},"sign_type":2,"authkey_ver":1})
                }
                4 | 6 => {
                    let path = if i == 4 {
                        "/gacha_info/api/getGachaLog"
                    } else {
                        "/common/gacha_record/api/getGachaLog"
                    };
                    assert!(first.starts_with(&format!("GET {path}?")));
                    let url = reqwest::Url::parse(&format!(
                        "http://localhost{}",
                        first.split_whitespace().nth(1).unwrap()
                    ))
                    .unwrap();
                    let q = url
                        .query_pairs()
                        .collect::<std::collections::HashMap<_, _>>();
                    assert_eq!(q["authkey"], "key+with/slash=");
                    assert_eq!(q["gacha_type"], if i == 4 { "301" } else { "11" });
                    assert_eq!(q["auth_appid"], "webview_gacha");
                    assert_eq!(q["region"], if i == 4 { "cn_gf01" } else { "prod_gf_cn" });
                    assert_eq!(q["game_biz"], if i == 4 { "hk4e_cn" } else { "hkrpg_cn" });
                    assert_eq!(q["end_id"], "0");
                    assert_eq!(q["page"], "1");
                    assert_eq!(q["size"], "20");
                    json!({"list":[{"uid":if i==4{"100"}else{"200"},"id":"1","name":"test"}]})
                }
                7 | 10 => {
                    assert!(first.starts_with("POST /binding/api/genAuthKey "));
                    json!({"authkey":"secret-never-in-error","authkey_ver":1,"sign_type":2})
                }
                8 => {
                    assert!(first.starts_with("GET /records?"));
                    json!({"list":[{"uid":"999"}]})
                }
                9 => {
                    assert!(first.starts_with("POST /binding/api/genAuthKey "));
                    Value::Null
                }
                11 => {
                    assert!(first.starts_with("GET /records?"));
                    Value::Null
                }
                _ => unreachable!(),
            };
            if matches!(i, 2 | 3 | 5 | 7 | 9 | 10) {
                assert!(request.contains("stoken=session-secret"));
                assert!(request.contains("ds:"));
                assert!(!request.contains("ephemeral-game-secret"));
            }
            if matches!(i, 4 | 6 | 8 | 11) {
                assert!(!request.to_lowercase().contains("cookie:"));
                assert!(!request.contains("session-secret"));
            }
            let response = if matches!(i, 9 | 11) {
                json!({"retcode":-100,"message":"secret-never-in-error","data":data})
            } else {
                json!({"retcode":0,"data":data})
            }
            .to_string();
            write!(stream,"HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",response.len(),response).unwrap();
        }
    });
    let mut client = Client::new().unwrap();

    client.binding = base.clone();
    client.api.passport = base.clone();
    let qr = client.create().await.unwrap();
    let State::Confirmed(session) = client.poll(&qr).await.unwrap() else {
        panic!("not confirmed")
    };
    let saved = serde_json::to_string(&session).unwrap();
    assert!(saved.contains("session-secret"));
    assert!(!saved.contains("cookie-is-not-stoken"));
    let roles = client.roles(&session).await.unwrap();
    assert_eq!(roles.len(), 2);
    for role in &roles {
        let (url, kind) = role.endpoint().unwrap();
        let path = reqwest::Url::parse(url).unwrap().path().to_string();
        assert_eq!(
            client
                .verify_at(&session, role, &format!("{base}{path}"), kind)
                .await
                .unwrap()
                .count,
            1
        );
    }
    let error = client
        .verify_at(&session, &roles[0], &format!("{base}/records"), 301)
        .await
        .err()
        .unwrap()
        .to_string();
    assert!(error.contains("UID"));
    assert!(!error.contains("secret"));
    let error = client
        .verify_at(&session, &roles[0], &format!("{base}/records"), 301)
        .await
        .err()
        .unwrap()
        .to_string();
    assert!(error.contains("重新扫码"));
    assert!(!error.contains("secret"));
    let error = client
        .verify_at(&session, &roles[1], &format!("{base}/records"), 11)
        .await
        .err()
        .unwrap()
        .to_string();
    assert!(error.contains("星铁跃迁接口拒绝"));
    assert!(error.contains("游戏内跃迁记录链接"));
    assert!(error.contains("-100"));
    assert!(!error.contains("重新扫码"));
    assert!(!error.contains("secret"));
    thread.join().unwrap();
}

#[test]
fn confirmed_without_stoken_does_not_save_cookie_token_as_session() {
    let data = json!({"tokens":[{"token_type":4,"token":"cookie-secret"}],"user_info":{"aid":"123","mid":"mid123"}});
    let error = session(&data, "device").err().unwrap().to_string();
    assert!(error.contains("未返回 SToken"));
    assert!(!error.contains("cookie-secret"));
}
