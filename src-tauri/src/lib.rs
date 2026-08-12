use serde::{Deserialize, Serialize};
use std::fs;
use std::path::PathBuf;
use std::process::Command;
use std::time::{Duration, Instant};
use tauri::{AppHandle, Emitter, Manager};

// ─── Constants ────────────────────────────────────────────────

const REPO_OWNER: &str = "h3110w0r1d-y";
const REPO_NAME: &str = "rocom-helper";
const ATOM_FEED_URL: &str = "https://github.com/h3110w0r1d-y/rocom-helper/releases.atom";

/// Mirror sources tested as available (prefix + original URL)
const MIRROR_SOURCES: &[&str] = &[
    "",
    "https://ghfast.top/",
    "https://gh-proxy.com/",
    "https://ghproxy.net/",
];

// ─── Data Structures ──────────────────────────────────────────

#[derive(Serialize, Deserialize, Clone, Debug)]
struct Settings {
    game_path: String,
    wegame_path: String,
    store_path: String,
    ask_before_update: bool,
}

impl Default for Settings {
    fn default() -> Self {
        let store = dirs::home_dir().unwrap_or_else(|| PathBuf::from("."));
        Settings {
            game_path: String::new(),
            wegame_path: String::new(),
            store_path: store.to_string_lossy().to_string(),
            ask_before_update: true,
        }
    }
}

#[derive(Serialize, Clone)]
struct VersionInfo {
    latest: Option<String>,
    local: Option<String>,
    updated: Option<String>,
    notes: Option<String>,
}

#[derive(Serialize, Clone)]
struct ReleaseInfo {
    version: String,
    updated: String,
    notes: String,
}

#[derive(Serialize, Clone)]
struct LogPayload {
    level: String,
    msg: String,
}

#[derive(Serialize, Clone)]
struct DownloadProgress {
    downloaded: u64,
    total: u64,
}

// ─── Helper Functions ─────────────────────────────────────────

fn get_settings_path(app: &AppHandle) -> PathBuf {
    let dir = app.path().app_config_dir().unwrap_or_else(|_| {
        dirs::home_dir()
            .unwrap_or_else(|| PathBuf::from("."))
            .join(".rocom-helper-launcher")
    });
    let _ = fs::create_dir_all(&dir);
    dir.join("settings.json")
}

fn get_store_dir(settings: &Settings) -> PathBuf {
    let p = PathBuf::from(&settings.store_path).join("RocomHelper");
    let _ = fs::create_dir_all(&p);
    p
}

fn get_version_file(store_dir: &PathBuf) -> PathBuf {
    store_dir.join("version.txt")
}

fn get_local_version(store_dir: &PathBuf) -> Option<String> {
    let vf = get_version_file(store_dir);
    fs::read_to_string(&vf)
        .ok()
        .map(|s| s.trim().to_string())
        .filter(|s| !s.is_empty())
}

fn find_helper_exe(store_dir: &PathBuf) -> Option<PathBuf> {
    if let Ok(entries) = fs::read_dir(store_dir) {
        let mut exes: Vec<PathBuf> = entries
            .filter_map(|e| e.ok())
            .map(|e| e.path())
            .filter(|p| {
                p.extension()
                    .map(|ext| ext.eq_ignore_ascii_case("exe"))
                    .unwrap_or(false)
            })
            .filter(|p| {
                let name = p
                    .file_name()
                    .map(|n| n.to_string_lossy().to_lowercase())
                    .unwrap_or_default();
                name.contains("roco") || name.contains("helper")
            })
            .collect();
        exes.sort_by(|a, b| {
            b.metadata()
                .map(|m| m.modified().unwrap_or(std::time::SystemTime::UNIX_EPOCH))
                .unwrap_or(std::time::SystemTime::UNIX_EPOCH)
                .cmp(
                    &a.metadata()
                        .map(|m| m.modified().unwrap_or(std::time::SystemTime::UNIX_EPOCH))
                        .unwrap_or(std::time::SystemTime::UNIX_EPOCH),
                )
        });
        exes.first().cloned()
    } else {
        None
    }
}

fn log_to_frontend(app: &AppHandle, level: &str, msg: &str) {
    let _ = app.emit(
        "backend-log",
        LogPayload {
            level: level.to_string(),
            msg: msg.to_string(),
        },
    );
}

fn load_settings_from_file(app: &AppHandle) -> Settings {
    let path = get_settings_path(app);
    match fs::read_to_string(&path) {
        Ok(content) => serde_json::from_str(&content).unwrap_or_default(),
        Err(_) => Settings::default(),
    }
}

/// Extract the inner text of an XML tag, handling both <tag> and <tag attr="...">
fn extract_xml_tag(xml: &str, tag: &str) -> Option<String> {
    let open_simple = format!("<{}>", tag);
    let open_attr = format!("<{} ", tag);
    
    let content_start = if let Some(pos) = xml.find(&open_simple) {
        pos + open_simple.len()
    } else if let Some(pos) = xml.find(&open_attr) {
        let after = &xml[pos + open_attr.len()..];
        let gt = after.find('>')?;
        pos + open_attr.len() + gt + 1
    } else {
        return None;
    };
    
    let close = format!("</{}>", tag);
    let rest = &xml[content_start..];
    let end = rest.find(&close)?;
    Some(rest[..end].trim().to_string())
}

/// Decode HTML entities in a string (e.g. &lt; -> <, &amp; -> &)
fn html_unescape(s: &str) -> String {
    s.replace("&amp;", "\x00AMP\x00")
     .replace("&lt;", "<")
     .replace("&gt;", ">")
     .replace("&quot;", "\"")
     .replace("&#39;", "'")
     .replace("&#x27;", "'")
     .replace("&#x2F;", "/")
     .replace("\x00AMP\x00", "&")
}

/// Fetch latest release info from GitHub Atom Feed (no API rate limit)
async fn fetch_latest_version_atom() -> Result<ReleaseInfo, String> {
    let client = reqwest::Client::builder()
        .user_agent("RocomHelper-Launcher/1.0")
        .timeout(Duration::from_secs(15))
        .build()
        .map_err(|e| format!("创建HTTP客户端失败: {}", e))?;

    let resp = client
        .get(ATOM_FEED_URL)
        .send()
        .await
        .map_err(|e| format!("请求Atom Feed失败: {}", e))?;

    if !resp.status().is_success() {
        return Err(format!("Atom Feed返回错误状态: {}", resp.status()));
    }

    let body = resp.text().await.map_err(|e| format!("读取响应失败: {}", e))?;

    // Parse XML: find first <entry>
    let entry_start = body
        .find("<entry>")
        .ok_or_else(|| "Atom Feed中未找到entry".to_string())?;
    let entry_rest = &body[entry_start..];
    let entry_end = entry_rest
        .find("</entry>")
        .ok_or_else(|| "Atom Feed中未找到entry结束".to_string())?;
    let entry = &entry_rest[..entry_end];

    let version = extract_xml_tag(entry, "title")
        .ok_or_else(|| "Atom Feed中未找到title".to_string())?;
    let updated = extract_xml_tag(entry, "updated").unwrap_or_default();
    let notes_raw = extract_xml_tag(entry, "content").unwrap_or_default();
    let notes = html_unescape(&notes_raw);

    Ok(ReleaseInfo {
        version,
        updated,
        notes,
    })
}

/// Construct the download URL from a version tag
fn construct_download_url(version: &str) -> String {
    format!(
        "https://github.com/{}/{}/releases/download/{}/roco_helper-{}.exe",
        REPO_OWNER, REPO_NAME, version, version
    )
}

/// Test all mirror sources and return them sorted by latency (fastest first)
async fn test_and_rank_sources(
    base_url: &str,
    app: &AppHandle,
) -> Vec<(String, String, u64)> {
    // (name, prefix, latency_ms)

    let client = match reqwest::Client::builder()
        .user_agent("RocomHelper-Launcher/1.0")
        .timeout(Duration::from_secs(8))
        .build()
    {
        Ok(c) => c,
        Err(_) => return vec![],
    };

    let mut sources: Vec<(String, String, u64)> = Vec::new();

    for &prefix in MIRROR_SOURCES {
        let full_url = format!("{}{}", prefix, base_url);
        let name = if prefix.is_empty() {
            "直连GitHub".to_string()
        } else {
            prefix
                .trim_end_matches('/')
                .trim_start_matches("https://")
                .to_string()
        };

        let start = Instant::now();
        let req = client.head(&full_url).send();
        match tokio::time::timeout(Duration::from_secs(8), req).await {
            Ok(Ok(resp)) if resp.status().is_success() => {
                let ms = start.elapsed().as_millis() as u64;
                sources.push((name, prefix.to_string(), ms));
            }
            _ => {
                log_to_frontend(&app, "info", &format!("加速源 {} 不可用，跳过", name));
            }
        }
    }

    sources.sort_by_key(|s| s.2);
    sources
}

/// Download file from a specific source URL with progress reporting
async fn download_from_url(
    url: &str,
    dest_path: &PathBuf,
    total_size: u64,
    app: &AppHandle,
) -> Result<(), String> {
    let client = reqwest::Client::builder()
        .user_agent("RocomHelper-Launcher/1.0")
        .timeout(Duration::from_secs(300))
        .build()
        .map_err(|e| format!("创建HTTP客户端失败: {}", e))?;

    let resp = client
        .get(url)
        .send()
        .await
        .map_err(|e| format!("下载请求失败: {}", e))?;

    if !resp.status().is_success() {
        return Err(format!("下载失败，HTTP状态: {}", resp.status()));
    }

    // Try to get content length if not provided
    let total = if total_size > 0 {
        total_size
    } else {
        resp.content_length().unwrap_or(0)
    };

    use futures_util::StreamExt;
    use tokio::io::AsyncWriteExt;

    let mut stream = resp.bytes_stream();
    let mut file = tokio::fs::File::create(dest_path)
        .await
        .map_err(|e| format!("创建文件失败: {}", e))?;

    let mut downloaded: u64 = 0;
    let mut last_report: u64 = 0;

    while let Some(chunk_result) = stream.next().await {
        let chunk = chunk_result.map_err(|e| format!("下载数据块失败: {}", e))?;

        file.write_all(&chunk)
            .await
            .map_err(|e| format!("写入文件失败: {}", e))?;

        downloaded += chunk.len() as u64;

        if downloaded - last_report >= 1_048_576 || (total > 0 && downloaded == total) {
            let percent = if total > 0 {
                (downloaded as f64 / total as f64 * 100.0) as u32
            } else {
                0
            };
            log_to_frontend(
                app,
                "info",
                &format!("下载进度: {}% ({:.1} MB)", percent, downloaded as f64 / 1_048_576.0),
            );
            let _ = app.emit(
                "download-progress",
                DownloadProgress {
                    downloaded,
                    total,
                },
            );
            last_report = downloaded;
        }
    }

    file.flush()
        .await
        .map_err(|e| format!("文件写入完成失败: {}", e))?;

    Ok(())
}

// ─── Tauri Commands ───────────────────────────────────────────

#[tauri::command]
async fn check_version(app: AppHandle) -> Result<VersionInfo, String> {
    let settings = load_settings_from_file(&app);
    let store_dir = get_store_dir(&settings);

    let local = get_local_version(&store_dir);

    let (latest, updated, notes) = match fetch_latest_version_atom().await {
        Ok(info) => {
            log_to_frontend(&app, "info", &format!("Atom Feed最新版本: {}", info.version));
            (Some(info.version), Some(info.updated), Some(info.notes))
        }
        Err(e) => {
            log_to_frontend(&app, "error", &format!("获取最新版本失败: {}", e));
            (None, None, None)
        }
    };

    Ok(VersionInfo { latest, local, updated, notes })
}

#[tauri::command]
async fn download_helper(app: AppHandle) -> Result<(), String> {
    let settings = load_settings_from_file(&app);
    let store_dir = get_store_dir(&settings);

    // Step 1: Get latest version from Atom Feed
    log_to_frontend(&app, "info", "正在获取版本信息 (Atom Feed)...");
    let release = fetch_latest_version_atom()
        .await
        .map_err(|e| {
            log_to_frontend(&app, "error", &format!("获取版本信息失败: {}", e));
            e
        })?;

    let version = release.version;
    log_to_frontend(&app, "info", &format!("目标版本: {}", version));

    // Step 2: Construct download URL
    let base_url = construct_download_url(&version);
    let file_name = format!("roco_helper-{}.exe", version);
    let dest_path = store_dir.join(&file_name);

    // Step 3: Test mirror sources and rank by speed
    log_to_frontend(&app, "info", "正在测试下载源速度...");
    let sources = test_and_rank_sources(&base_url, &app).await;

    if sources.is_empty() {
        let msg = "所有下载源均不可用".to_string();
        log_to_frontend(&app, "error", &msg);
        return Err(msg);
    }

    let source_list: Vec<String> = sources
        .iter()
        .map(|(name, _, ms)| format!("{} ({}ms)", name, ms))
        .collect();
    log_to_frontend(&app, "info", &format!("可用下载源: {}", source_list.join(", ")));

    // Step 4: Try each source in order of speed
    let mut last_error = String::new();

    for (idx, (name, prefix, _ms)) in sources.iter().enumerate() {
        let full_url = format!("{}{}", prefix, base_url);
        log_to_frontend(
            &app,
            "info",
            &format!("[{}/{}] 尝试从 {} 下载...", idx + 1, sources.len(), name),
        );

        // Get file size from HEAD request for progress display
        let total_size = {
            let client = reqwest::Client::builder()
                .user_agent("RocomHelper-Launcher/1.0")
                .timeout(Duration::from_secs(10))
                .build()
                .map_err(|e| format!("创建HTTP客户端失败: {}", e))?;

            match client.head(&full_url).send().await {
                Ok(resp) if resp.status().is_success() => resp.content_length().unwrap_or(0),
                _ => 0,
            }
        };

        if total_size > 0 {
            log_to_frontend(
                &app,
                "info",
                &format!("文件大小: {:.1} MB", total_size as f64 / 1_048_576.0),
            );
        }

        match download_from_url(&full_url, &dest_path, total_size, &app).await {
            Ok(()) => {
                // Write version file
                let version_path = get_version_file(&store_dir);
                fs::write(&version_path, &version)
                    .map_err(|e| format!("写入版本文件失败: {}", e))?;

                // Clean up old exe files
                if let Ok(entries) = fs::read_dir(&store_dir) {
                    for entry in entries.filter_map(|e| e.ok()) {
                        let path = entry.path();
                        if path.extension().map(|e| e.eq_ignore_ascii_case("exe")).unwrap_or(false)
                            && path != dest_path
                        {
                            let n = path
                                .file_name()
                                .map(|n| n.to_string_lossy().to_string())
                                .unwrap_or_default();
                            if n.to_lowercase().contains("roco")
                                || n.to_lowercase().contains("helper")
                            {
                                let _ = fs::remove_file(&path);
                                log_to_frontend(&app, "info", &format!("清理旧文件: {}", n));
                            }
                        }
                    }
                }

                log_to_frontend(
                    &app,
                    "success",
                    &format!("下载完成: {} ({}) via {}", file_name, version, name),
                );
                return Ok(());
            }
            Err(e) => {
                log_to_frontend(&app, "warning", &format!("{} 下载失败: {}", name, e));
                last_error = e;
                // Try next source
            }
        }
    }

    Err(format!("所有下载源均失败，最后错误: {}", last_error))
}

#[tauri::command]
async fn launch_rocom(app: AppHandle) -> Result<(), String> {
    let settings = load_settings_from_file(&app);
    let store_dir = get_store_dir(&settings);

    let exe = find_helper_exe(&store_dir).ok_or_else(|| {
        let msg = "未找到 Rocom Helper 可执行文件，请先下载".to_string();
        log_to_frontend(&app, "error", &msg);
        msg
    })?;

    log_to_frontend(&app, "info", &format!("启动 Rocom Helper: {}", exe.display()));

    Command::new(&exe)
        .spawn()
        .map_err(|e| {
            let msg = format!("启动 Rocom Helper 失败: {}", e);
            log_to_frontend(&app, "error", &msg);
            msg
        })?;

    log_to_frontend(&app, "success", "Rocom Helper 已启动");
    Ok(())
}

#[tauri::command]
async fn launch_game(app: AppHandle, game_type: String) -> Result<(), String> {
    let settings = load_settings_from_file(&app);

    let path = match game_type.as_str() {
        "game" => &settings.game_path,
        "wegame" => &settings.wegame_path,
        _ => return Err(format!("未知的启动类型: {}", game_type)),
    };

    if path.is_empty() {
        let msg = format!("{} 路径未设置", game_type);
        log_to_frontend(&app, "warning", &msg);
        return Err(msg);
    }

    let exe_path = PathBuf::from(path);
    if !exe_path.exists() {
        let msg = format!("{} 路径不存在: {}", game_type, path);
        log_to_frontend(&app, "error", &msg);
        return Err(msg);
    }

    log_to_frontend(&app, "info", &format!("启动 {}: {}", game_type, path));

    Command::new(&exe_path)
        .spawn()
        .map_err(|e| {
            let msg = format!("启动 {} 失败: {}", game_type, e);
            log_to_frontend(&app, "error", &msg);
            msg
        })?;

    log_to_frontend(&app, "success", &format!("{} 已启动", game_type));
    Ok(())
}

#[tauri::command]
async fn test_github_connectivity(app: AppHandle) -> Result<bool, String> {
    log_to_frontend(&app, "info", "正在测试 GitHub 连通性...");
    let client = reqwest::Client::builder()
        .user_agent("RocomHelper-Launcher/1.0")
        .timeout(Duration::from_secs(10))
        .build()
        .map_err(|e| format!("创建HTTP客户端失败: {}", e))?;

    // Test Atom Feed URL instead of API (no rate limit)
    match client.get(ATOM_FEED_URL).send().await {
        Ok(resp) => {
            if resp.status().is_success() {
                log_to_frontend(&app, "success", "GitHub 连通性测试通过");
                Ok(true)
            } else {
                log_to_frontend(
                    &app,
                    "warning",
                    &format!("GitHub 返回非成功状态: {}", resp.status()),
                );
                Ok(false)
            }
        }
        Err(e) => {
            log_to_frontend(&app, "error", &format!("GitHub 连接失败: {}", e));
            Ok(false)
        }
    }
}

#[tauri::command]
fn delete_helper(app: AppHandle) -> Result<(), String> {
    let settings = load_settings_from_file(&app);
    let store_dir = get_store_dir(&settings);

    let mut deleted_any = false;

    if let Ok(entries) = fs::read_dir(&store_dir) {
        for entry in entries.filter_map(|e| e.ok()) {
            let path = entry.path();
            if path.extension().map(|e| e.eq_ignore_ascii_case("exe")).unwrap_or(false) {
                let name = path
                    .file_name()
                    .map(|n| n.to_string_lossy().to_string())
                    .unwrap_or_default();
                if name.to_lowercase().contains("roco") || name.to_lowercase().contains("helper") {
                    match fs::remove_file(&path) {
                        Ok(_) => {
                            log_to_frontend(&app, "info", &format!("已删除: {}", name));
                            deleted_any = true;
                        }
                        Err(e) => {
                            log_to_frontend(&app, "error", &format!("删除 {} 失败: {}", name, e));
                        }
                    }
                }
            }
        }
    }

    let version_path = get_version_file(&store_dir);
    if version_path.exists() {
        let _ = fs::remove_file(&version_path);
        log_to_frontend(&app, "info", "已删除版本记录文件");
        deleted_any = true;
    }

    if !deleted_any {
        log_to_frontend(&app, "warning", "未找到需要删除的文件");
    } else {
        log_to_frontend(&app, "success", "本地 Rocom Helper 已清除");
    }

    Ok(())
}

#[tauri::command]
fn get_settings(app: AppHandle) -> Result<Settings, String> {
    Ok(load_settings_from_file(&app))
}

#[tauri::command]
fn save_settings(app: AppHandle, settings: Settings) -> Result<(), String> {
    let path = get_settings_path(&app);
    let json = serde_json::to_string_pretty(&settings)
        .map_err(|e| format!("序列化设置失败: {}", e))?;
    fs::write(&path, json).map_err(|e| format!("写入设置文件失败: {}", e))?;
    Ok(())
}

// ─── App Entry Point ──────────────────────────────────────────

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_shell::init())
        .invoke_handler(tauri::generate_handler![
            check_version,
            download_helper,
            delete_helper,
            launch_rocom,
            launch_game,
            test_github_connectivity,
            get_settings,
            save_settings,
        ])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}
