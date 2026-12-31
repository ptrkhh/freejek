#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let app = tauri::Builder::default().plugin(tauri_plugin_opener::init());
    #[cfg(target_os = "android")]
    let app = app.plugin(freejek_only());
    app.run(tauri::generate_context!())
        .expect("error while running tauri application");
}

/// The Android app is freejek.org in a web view. Every other site opens in the phone's browser. `SITES` in MainActivity.kt
/// has the same two.
#[cfg(target_os = "android")]
fn freejek_only() -> tauri::plugin::TauriPlugin<tauri::Wry> {
    use tauri_plugin_opener::OpenerExt;
    tauri::plugin::Builder::new("freejek-only")
        .on_navigation(|webview, url| {
            let ours = matches!(
                url.origin().ascii_serialization().as_str(),
                "https://freejek.org" | "https://staging.freejek.org"
            );
            if !ours {
                let (webview, url) = (webview.clone(), url.to_string());
                // Opening waits for the main thread, which is the one that asks here.
                std::thread::spawn(move || webview.opener().open_url(url, None::<&str>));
            }
            ours
        })
        .build()
}
