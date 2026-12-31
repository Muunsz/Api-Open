#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use serde::{Deserialize, Serialize};
use std::collections::HashMap;
use std::fs;
use std::io::{BufRead, BufReader, Read, Write};
use std::net::TcpListener;
use std::path::PathBuf;
use std::process::{Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex, OnceLock};
use std::time::Instant;
use tauri::Manager;

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct ClientCertPayload {
    cert_pem: Option<String>,
    key_pem: Option<String>,
    ca_pem: Option<String>,
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct TunnelProxyPayload {
    url: String,
    username: Option<String>,
    password: Option<String>,
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct HttpExecutePayload {
    method: String,
    url: String,
    headers: Option<HashMap<String, String>>,
    body: Option<serde_json::Value>,
    timeout_ms: Option<u64>,
    follow_redirects: Option<bool>,
    max_redirects: Option<usize>,
    verify_ssl: Option<bool>,
    client_cert: Option<ClientCertPayload>,
    tunnel_proxy: Option<TunnelProxyPayload>,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct HttpExecuteResult {
    status_code: u16,
    status_text: String,
    headers: HashMap<String, String>,
    body: String,
    size_bytes: usize,
    duration_ms: u128,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct ShellResult {
    ok: bool,
    code: i32,
    stdout: String,
    stderr: String,
}

#[tauri::command]
fn get_app_version(app: tauri::AppHandle) -> String {
    app.package_info().version.to_string()
}

fn parse_semver_tuple(v: &str) -> (u64, u64, u64) {
    let clean = v.trim().trim_start_matches('v');
    let mut parts = clean.split('.').map(|s| {
        s.chars()
            .take_while(|c| c.is_ascii_digit())
            .collect::<String>()
            .parse::<u64>()
            .unwrap_or(0)
    });
    (
        parts.next().unwrap_or(0),
        parts.next().unwrap_or(0),
        parts.next().unwrap_or(0),
    )
}

#[tauri::command]
async fn check_for_updates(app: tauri::AppHandle) -> Result<serde_json::Value, String> {
    let current_version = app.package_info().version.to_string();
    let client = reqwest::Client::builder()
        .timeout(std::time::Duration::from_secs(12))
        .build()
        .map_err(|e| format!("HTTP client error: {e}"))?;

    let resp = client
        .get("https://api.github.com/repos/Muunsz/Api-Open/releases/latest")
        .header("User-Agent", "Api-Open-Desktop-Rust")
        .header("Accept", "application/vnd.github+json")
        .send()
        .await
        .map_err(|e| format!("Update check failed: {e}"))?;

    if !resp.status().is_success() {
        return Ok(serde_json::json!({
            "currentVersion": current_version,
            "latestVersion": current_version,
            "updateAvailable": false,
            "error": format!("GitHub API HTTP {}", resp.status().as_u16())
        }));
    }

    let data: serde_json::Value = resp
        .json()
        .await
        .map_err(|e| format!("Invalid release JSON: {e}"))?;

    let tag = data["tag_name"].as_str().unwrap_or("");
    let latest_version = tag.trim().trim_start_matches('v').to_string();

    let target_asset = if cfg!(target_os = "windows") {
        "Api-Open-Rust-Windows.exe"
    } else if cfg!(target_os = "macos") {
        "Api-Open-Rust-macOS.dmg"
    } else {
        "Api-Open-Rust-Linux.deb"
    };

    let mut download_url: Option<String> = None;
    if let Some(assets) = data["assets"].as_array() {
        for a in assets {
            if a["name"].as_str() == Some(target_asset) {
                download_url = a["browser_download_url"].as_str().map(|s| s.to_string());
                break;
            }
        }
    }

    let is_newer = parse_semver_tuple(&latest_version) > parse_semver_tuple(&current_version);
    Ok(serde_json::json!({
        "currentVersion": current_version,
        "latestVersion": if latest_version.is_empty() { current_version.clone() } else { latest_version },
        "updateAvailable": is_newer && download_url.is_some(),
        "updateMode": "in_app",
        "releaseName": data["name"].as_str().unwrap_or(tag),
        "releaseNotes": data["body"].as_str().unwrap_or(""),
        "releaseUrl": data["html_url"].as_str().unwrap_or("https://github.com/Muunsz/Api-Open/releases/latest"),
        "downloadUrl": download_url,
        "assetName": target_asset
    }))
}

#[tauri::command]
async fn download_and_install_update(
    app: tauri::AppHandle,
    url: String,
    file_name: Option<String>,
) -> Result<serde_json::Value, String> {
    if !url.starts_with("https://") && !url.starts_with("http://") {
        return Ok(serde_json::json!({ "ok": false, "error": "Invalid update URL" }));
    }

    let default_name = if cfg!(target_os = "windows") {
        "Api-Open-Rust-Windows.exe"
    } else if cfg!(target_os = "macos") {
        "Api-Open-Rust-macOS.dmg"
    } else {
        "Api-Open-Rust-Linux.deb"
    };
    let safe_name = file_name
        .as_deref()
        .and_then(|s| std::path::Path::new(s).file_name())
        .and_then(|s| s.to_str())
        .unwrap_or(default_name);

    let dest_path = std::env::temp_dir().join(safe_name);

    let client = reqwest::Client::builder()
        .timeout(std::time::Duration::from_secs(300))
        .build()
        .map_err(|e| format!("HTTP client error: {e}"))?;

    let mut resp = client
        .get(&url)
        .header("User-Agent", "Api-Open-Desktop-Rust")
        .send()
        .await
        .map_err(|e| format!("Download failed: {e}"))?;

    if !resp.status().is_success() {
        return Ok(serde_json::json!({
            "ok": false,
            "error": format!("Download failed with HTTP {}", resp.status().as_u16())
        }));
    }

    let total_bytes = resp.content_length().unwrap_or(0);
    let mut file = fs::File::create(&dest_path)
        .map_err(|e| format!("Failed to create installer file: {e}"))?;

    let mut received_bytes: u64 = 0;
    let mut last_emit = Instant::now();

    while let Some(chunk) = resp.chunk().await.map_err(|e| format!("Download stream error: {e}"))? {
        file.write_all(&chunk)
            .map_err(|e| format!("Write error: {e}"))?;
        received_bytes += chunk.len() as u64;

        if last_emit.elapsed().as_millis() >= 150 {
            last_emit = Instant::now();
            let percent = if total_bytes > 0 {
                ((received_bytes as f64 / total_bytes as f64) * 100.0).min(99.0) as u64
            } else {
                0
            };
            if let Some(win) = app.get_webview_window("main") {
                let js = format!(
                    "window.__apiOpenDispatchUpdateProgress && window.__apiOpenDispatchUpdateProgress({{\"percent\":{},\"receivedBytes\":{},\"totalBytes\":{}}})",
                    percent, received_bytes, total_bytes
                );
                let _ = win.eval(&js);
            }
        }
    }
    drop(file);

    if let Some(win) = app.get_webview_window("main") {
        let js = format!(
            "window.__apiOpenDispatchUpdateProgress && window.__apiOpenDispatchUpdateProgress({{\"percent\":100,\"receivedBytes\":{},\"totalBytes\":{}}})",
            received_bytes, total_bytes
        );
        let _ = win.eval(&js);
    }

    #[cfg(target_os = "windows")]
    {
        let exe_path = std::env::current_exe()
            .map_err(|e| format!("Failed to locate current executable: {e}"))?;
        let exe_name = exe_path
            .file_name()
            .and_then(|s| s.to_str())
            .unwrap_or("Api-Open V2.exe");
        let stamp = Instant::now().elapsed().as_nanos();
        let temp_dir = std::env::temp_dir();
        let batch_path = temp_dir.join(format!("api-open-rust-updater-{}.cmd", stamp));
        let vbs_path = temp_dir.join(format!("api-open-rust-updater-{}.vbs", stamp));

        let dest_str = dest_path.to_string_lossy();
        let exe_str = exe_path.to_string_lossy();
        let vbs_str = vbs_path.to_string_lossy();
        let batch_str = batch_path.to_string_lossy();

        let batch_content = format!(
            "@echo off\r\n\
timeout /t 2 /nobreak >nul\r\n\
taskkill /F /IM \"{exe_name}\" >nul 2>&1\r\n\
timeout /t 1 /nobreak >nul\r\n\
\"{dest_str}\" /S\r\n\
timeout /t 1 /nobreak >nul\r\n\
if exist \"{exe_str}\" start \"\" \"{exe_str}\"\r\n\
del \"{vbs_str}\" >nul 2>&1\r\n\
del \"%~f0\" >nul 2>&1\r\n"
        );
        fs::write(&batch_path, batch_content)
            .map_err(|e| format!("Failed to write updater script: {e}"))?;

        let vbs_content = format!(
            "CreateObject(\"WScript.Shell\").Run \"\"\"{}\"\"\", 0, False\r\n",
            batch_str.replace('"', "\"\"")
        );
        fs::write(&vbs_path, vbs_content)
            .map_err(|e| format!("Failed to write updater launcher: {e}"))?;

        Command::new("wscript.exe")
            .arg(&vbs_path)
            .spawn()
            .map_err(|e| format!("Failed to start background updater: {e}"))?;

        let app_handle = app.clone();
        std::thread::spawn(move || {
            std::thread::sleep(std::time::Duration::from_millis(250));
            app_handle.exit(0);
        });

        return Ok(serde_json::json!({
            "ok": true,
            "installing": true,
            "filePath": dest_path.to_string_lossy()
        }));
    }
    #[cfg(target_os = "macos")]
    {
        Command::new("open")
            .arg(&dest_path)
            .spawn()
            .map_err(|e| format!("Failed to open installer: {e}"))?;
        return Ok(serde_json::json!({
            "ok": true,
            "installing": false,
            "filePath": dest_path.to_string_lossy()
        }));
    }
    #[cfg(all(not(target_os = "windows"), not(target_os = "macos")))]
    {
        Command::new("xdg-open")
            .arg(&dest_path)
            .spawn()
            .map_err(|e| format!("Failed to open installer: {e}"))?;
        return Ok(serde_json::json!({
            "ok": true,
            "installing": false,
            "filePath": dest_path.to_string_lossy()
        }));
    }
}

#[tauri::command]
async fn execute_http_request(payload: HttpExecutePayload) -> Result<HttpExecuteResult, String> {
    let method = reqwest::Method::from_bytes(payload.method.trim().to_uppercase().as_bytes())
        .map_err(|e| format!("Invalid HTTP method: {e}"))?;
    let timeout = std::time::Duration::from_millis(payload.timeout_ms.unwrap_or(15_000).min(60_000));

    let redirect_policy = if payload.follow_redirects.unwrap_or(true) {
        reqwest::redirect::Policy::limited(payload.max_redirects.unwrap_or(10))
    } else {
        reqwest::redirect::Policy::none()
    };

    let mut builder = reqwest::Client::builder()
        .timeout(timeout)
        .redirect(redirect_policy)
        .danger_accept_invalid_certs(!payload.verify_ssl.unwrap_or(true));

    if let Some(proxy_cfg) = payload.tunnel_proxy {
        let p_url = proxy_cfg.url.trim();
        if !p_url.is_empty() {
            let mut proxy = reqwest::Proxy::all(p_url)
                .map_err(|e| format!("Invalid proxy URL: {e}"))?;
            if let Some(user) = proxy_cfg.username.filter(|u| !u.is_empty()) {
                proxy = proxy.basic_auth(&user, proxy_cfg.password.as_deref().unwrap_or(""));
            }
            builder = builder.proxy(proxy);
        }
    }

    if let Some(cert_cfg) = payload.client_cert {
        if let Some(ca) = cert_cfg.ca_pem.filter(|s| !s.trim().is_empty()) {
            let ca_cert = reqwest::Certificate::from_pem(ca.as_bytes())
                .map_err(|e| format!("Invalid CA PEM: {e}"))?;
            builder = builder.add_root_certificate(ca_cert);
        }
        if let (Some(cert), Some(key)) = (
            cert_cfg.cert_pem.filter(|s| !s.trim().is_empty()),
            cert_cfg.key_pem.filter(|s| !s.trim().is_empty()),
        ) {
            let combined = format!("{}\n{}", cert.trim(), key.trim());
            let identity = reqwest::Identity::from_pem(combined.as_bytes())
                .map_err(|e| format!("Invalid client cert/key PEM: {e}"))?;
            builder = builder.identity(identity);
        }
    }

    let client = builder
        .build()
        .map_err(|e| format!("HTTP client error: {e}"))?;

    let mut req = client.request(method.clone(), payload.url.trim());
    if let Some(hdrs) = payload.headers {
        for (k, v) in hdrs {
            if !k.trim().is_empty() {
                req = req.header(k.trim(), v);
            }
        }
    }
    if method != reqwest::Method::GET && method != reqwest::Method::HEAD {
        if let Some(body_val) = payload.body {
            let body_str = match body_val {
                serde_json::Value::String(s) => s,
                serde_json::Value::Null => String::new(),
                other => other.to_string(),
            };
            if !body_str.is_empty() {
                req = req.body(body_str);
            }
        }
    }

    let start = Instant::now();
    let resp = req.send().await.map_err(|e| format!("Request failed: {e}"))?;
    let duration_ms = start.elapsed().as_millis();
    let status = resp.status();

    let mut resp_headers = HashMap::new();
    for (k, v) in resp.headers().iter() {
        if let Ok(val) = v.to_str() {
            resp_headers.insert(k.to_string(), val.to_string());
        }
    }

    let bytes = resp.bytes().await.map_err(|e| format!("Read body failed: {e}"))?;
    let size_bytes = bytes.len();
    let body = String::from_utf8_lossy(&bytes).to_string();

    Ok(HttpExecuteResult {
        status_code: status.as_u16(),
        status_text: status.canonical_reason().unwrap_or("").to_string(),
        headers: resp_headers,
        body,
        size_bytes,
        duration_ms,
    })
}

#[tauri::command]
async fn run_shell_command(cwd: String, command: String) -> Result<ShellResult, String> {
    let output = if cfg!(target_os = "windows") {
        Command::new("powershell.exe")
            .args(["-NoLogo", "-NoProfile", "-Command", &command])
            .current_dir(&cwd)
            .output()
    } else {
        Command::new("/bin/sh")
            .args(["-c", &command])
            .current_dir(&cwd)
            .output()
    }
    .map_err(|e| format!("Failed to spawn shell: {e}"))?;

    Ok(ShellResult {
        ok: output.status.success(),
        code: output.status.code().unwrap_or(-1),
        stdout: String::from_utf8_lossy(&output.stdout).to_string(),
        stderr: String::from_utf8_lossy(&output.stderr).to_string(),
    })
}

#[tauri::command]
async fn git_exec(cwd: String, args: Vec<String>) -> Result<ShellResult, String> {
    let output = Command::new("git")
        .args(&args)
        .current_dir(&cwd)
        .env("GIT_TERMINAL_PROMPT", "0")
        .output()
        .map_err(|e| format!("Failed to run git: {e}"))?;

    Ok(ShellResult {
        ok: output.status.success(),
        code: output.status.code().unwrap_or(-1),
        stdout: String::from_utf8_lossy(&output.stdout).to_string(),
        stderr: String::from_utf8_lossy(&output.stderr).to_string(),
    })
}

#[tauri::command]
async fn local_db_query(connection_url: String, sql: String) -> Result<ShellResult, String> {
    let lower = connection_url.trim().to_lowercase();
    let output = if lower.starts_with("postgres://") || lower.starts_with("postgresql://") {
        Command::new("psql")
            .args([connection_url.trim(), "-X", "-A", "-F", "\t", "-c", &sql])
            .output()
    } else if lower.starts_with("sqlite:") || lower.ends_with(".db") || lower.ends_with(".sqlite") {
        let path = connection_url.trim().trim_start_matches("sqlite://").trim_start_matches("sqlite:");
        Command::new("sqlite3")
            .args(["-json", path, &sql])
            .output()
    } else {
        return Err("Unsupported local DB URL. Use postgresql:// or sqlite://".to_string());
    }
    .map_err(|e| format!("Failed to run DB CLI: {e}"))?;

    Ok(ShellResult {
        ok: output.status.success(),
        code: output.status.code().unwrap_or(-1),
        stdout: String::from_utf8_lossy(&output.stdout).to_string(),
        stderr: String::from_utf8_lossy(&output.stderr).to_string(),
    })
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct SelectFolderResult {
    canceled: bool,
    path: Option<String>,
}

#[tauri::command]
async fn select_folder(title: Option<String>) -> Result<SelectFolderResult, String> {
    let prompt = title.unwrap_or_else(|| "Select Folder".to_string()).replace('"', "'");
    let output = if cfg!(target_os = "windows") {
        let script = format!(
            "Add-Type -AssemblyName System.Windows.Forms; $d = New-Object System.Windows.Forms.FolderBrowserDialog; $d.Description = '{}'; if ($d.ShowDialog() -eq 'OK') {{ Write-Output $d.SelectedPath }}",
            prompt
        );
        Command::new("powershell.exe")
            .args(["-NoLogo", "-NoProfile", "-Command", &script])
            .output()
    } else if cfg!(target_os = "macos") {
        Command::new("osascript")
            .args(["-e", &format!("POSIX path of (choose folder with prompt \"{}\")", prompt)])
            .output()
    } else {
        Command::new("zenity")
            .args(["--file-selection", "--directory", "--title", &prompt])
            .output()
    };

    match output {
        Ok(out) if out.status.success() => {
            let p = String::from_utf8_lossy(&out.stdout).trim().to_string();
            if p.is_empty() {
                Ok(SelectFolderResult { canceled: true, path: None })
            } else {
                Ok(SelectFolderResult { canceled: false, path: Some(p) })
            }
        }
        _ => Ok(SelectFolderResult { canceled: true, path: None }),
    }
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct SyncFileItem {
    name: String,
    content: String,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct SyncWriteResult {
    ok: bool,
    written: usize,
    error: Option<String>,
}

#[tauri::command]
async fn git_sync_write(folder_path: String, files: Vec<SyncFileItem>) -> Result<SyncWriteResult, String> {
    let base = PathBuf::from(&folder_path);
    if let Err(e) = fs::create_dir_all(&base) {
        return Ok(SyncWriteResult { ok: false, written: 0, error: Some(e.to_string()) });
    }
    let mut written = 0usize;
    for f in files {
        let rel = f.name.trim_start_matches(['/', '\\']);
        let target = base.join(rel);
        if let Some(parent) = target.parent() {
            let _ = fs::create_dir_all(parent);
        }
        if let Err(e) = fs::write(&target, f.content.as_bytes()) {
            return Ok(SyncWriteResult { ok: false, written, error: Some(e.to_string()) });
        }
        written += 1;
    }
    Ok(SyncWriteResult { ok: true, written, error: None })
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct SyncReadFile {
    name: String,
    content: String,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct SyncReadResult {
    ok: bool,
    files: Vec<SyncReadFile>,
    error: Option<String>,
}

#[tauri::command]
async fn git_sync_read(folder_path: String) -> Result<SyncReadResult, String> {
    let base = PathBuf::from(&folder_path);
    let mut files = Vec::new();
    let entries = match fs::read_dir(&base) {
        Ok(e) => e,
        Err(e) => return Ok(SyncReadResult { ok: false, files, error: Some(e.to_string()) }),
    };
    for entry in entries.flatten() {
        let path = entry.path();
        if path.is_file() {
            if let Ok(content) = fs::read_to_string(&path) {
                if let Some(name) = path.file_name().and_then(|n| n.to_str()) {
                    files.push(SyncReadFile { name: name.to_string(), content });
                }
            }
        }
    }
    Ok(SyncReadResult { ok: true, files, error: None })
}

#[derive(Deserialize, Clone)]
#[serde(rename_all = "camelCase")]
struct LocalMockEndpoint {
    method: String,
    path: String,
    status_code: Option<u16>,
    body: Option<String>,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct LocalMockStartResult {
    ok: bool,
    url: Option<String>,
    error: Option<String>,
}

static MOCK_STOP_FLAG: OnceLock<Mutex<Option<Arc<AtomicBool>>>> = OnceLock::new();

#[tauri::command]
async fn local_mock_start(port: Option<u16>, endpoints: Vec<LocalMockEndpoint>) -> Result<LocalMockStartResult, String> {
    let flag_lock = MOCK_STOP_FLAG.get_or_init(|| Mutex::new(None));
    if let Ok(mut guard) = flag_lock.lock() {
        if let Some(prev) = guard.take() {
            prev.store(true, Ordering::SeqCst);
        }
    }

    let bind_port = port.unwrap_or(4010);
    let addr = format!("127.0.0.1:{}", bind_port);
    let listener = match TcpListener::bind(&addr) {
        Ok(l) => l,
        Err(e) => return Ok(LocalMockStartResult { ok: false, url: None, error: Some(e.to_string()) }),
    };
    let _ = listener.set_nonblocking(true);

    let stop = Arc::new(AtomicBool::new(false));
    if let Ok(mut guard) = flag_lock.lock() {
        *guard = Some(stop.clone());
    }

    std::thread::spawn(move || {
        while !stop.load(Ordering::SeqCst) {
            match listener.accept() {
                Ok((mut stream, _)) => {
                    let mut buf = [0u8; 4096];
                    let n = stream.read(&mut buf).unwrap_or(0);
                    let req_str = String::from_utf8_lossy(&buf[..n]);
                    let first_line = req_str.lines().next().unwrap_or("");
                    let mut parts = first_line.split_whitespace();
                    let method = parts.next().unwrap_or("GET").to_uppercase();
                    let raw_path = parts.next().unwrap_or("/");
                    let clean_path = raw_path.split('?').next().unwrap_or("/");

                    let matched = endpoints.iter().find(|ep| {
                        ep.method.eq_ignore_ascii_case(&method)
                            && (ep.path == clean_path || ep.path.trim_end_matches('/') == clean_path.trim_end_matches('/'))
                    });

                    let (status, body) = match matched {
                        Some(ep) => (ep.status_code.unwrap_or(200), ep.body.clone().unwrap_or_else(|| "{}".to_string())),
                        None => (404, format!(r#"{{"error":"No local mock endpoint matched {} {}"}}"#, method, clean_path)),
                    };

                    let resp = format!(
                        "HTTP/1.1 {} OK\r\nContent-Type: application/json\r\nAccess-Control-Allow-Origin: *\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",
                        status,
                        body.len(),
                        body
                    );
                    let _ = stream.write_all(resp.as_bytes());
                }
                Err(ref e) if e.kind() == std::io::ErrorKind::WouldBlock => {
                    std::thread::sleep(std::time::Duration::from_millis(25));
                }
                Err(_) => break,
            }
        }
    });

    Ok(LocalMockStartResult {
        ok: true,
        url: Some(format!("http://{}", addr)),
        error: None,
    })
}

#[tauri::command]
async fn local_mock_stop() -> Result<serde_json::Value, String> {
    let flag_lock = MOCK_STOP_FLAG.get_or_init(|| Mutex::new(None));
    if let Ok(mut guard) = flag_lock.lock() {
        if let Some(prev) = guard.take() {
            prev.store(true, Ordering::SeqCst);
        }
    }
    Ok(serde_json::json!({ "ok": true }))
}

#[tauri::command]
async fn mcp_stdio_call(
    command: String,
    args: Vec<String>,
    method: String,
    params: Option<serde_json::Value>,
) -> Result<serde_json::Value, String> {
    let mut child = Command::new(&command)
        .args(&args)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .map_err(|e| format!("Failed to spawn MCP server '{}': {}", command, e))?;

    let mut stdin = child.stdin.take().ok_or("Failed to open MCP stdin")?;
    let init_req = serde_json::json!({
        "jsonrpc": "2.0",
        "id": 1,
        "method": "initialize",
        "params": {
            "protocolVersion": "2024-11-05",
            "capabilities": {},
            "clientInfo": { "name": "Api-Open", "version": "2.1.2" }
        }
    });
    let target_req = serde_json::json!({
        "jsonrpc": "2.0",
        "id": 2,
        "method": method,
        "params": params.unwrap_or_else(|| serde_json::json!({}))
    });

    let payload = format!("{}\n{}\n", init_req, target_req);
    stdin
        .write_all(payload.as_bytes())
        .map_err(|e| format!("Failed writing to MCP stdin: {}", e))?;
    drop(stdin);

    let stdout = child.stdout.take().ok_or("Failed to open MCP stdout")?;
    let reader = BufReader::new(stdout);
    let mut lines: Vec<String> = Vec::new();
    for line in reader.lines().take(20) {
        if let Ok(l) = line {
            if !l.trim().is_empty() {
                lines.push(l);
            }
        }
    }
    let _ = child.kill();
    let _ = child.wait();

    Ok(serde_json::json!({
        "ok": true,
        "responses": lines
    }))
}

#[tauri::command]
fn open_external(url: String) -> Result<bool, String> {
    if !url.starts_with("https://") && !url.starts_with("http://") {
        return Ok(false);
    }

    #[cfg(target_os = "windows")]
    {
        let mut candidates = vec![
            r"C:\Program Files\Google\Chrome\Application\chrome.exe".to_string(),
            r"C:\Program Files (x86)\Google\Chrome\Application\chrome.exe".to_string(),
        ];
        if let Ok(local_app) = std::env::var("LOCALAPPDATA") {
            candidates.push(format!(r"{}\Google\Chrome\Application\chrome.exe", local_app));
        }
        for chrome in candidates {
            if std::path::Path::new(&chrome).exists() {
                if Command::new(&chrome).arg(&url).spawn().is_ok() {
                    return Ok(true);
                }
            }
        }
        Command::new("cmd")
            .args(["/C", "start", "", &url])
            .spawn()
            .map_err(|e| format!("Failed to open browser: {}", e))?;
        return Ok(true);
    }

    #[cfg(target_os = "macos")]
    {
        Command::new("open")
            .arg(&url)
            .spawn()
            .map_err(|e| format!("Failed to open browser: {}", e))?;
        return Ok(true);
    }

    #[cfg(all(not(target_os = "windows"), not(target_os = "macos")))]
    {
        Command::new("xdg-open")
            .arg(&url)
            .spawn()
            .map_err(|e| format!("Failed to open browser: {}", e))?;
        return Ok(true);
    }
}

static OAUTH_STOP_FLAG: OnceLock<Mutex<Option<Arc<AtomicBool>>>> = OnceLock::new();

#[tauri::command]
async fn start_oauth_loopback(app: tauri::AppHandle) -> Result<serde_json::Value, String> {
    let flag_lock = OAUTH_STOP_FLAG.get_or_init(|| Mutex::new(None));
    if let Ok(mut guard) = flag_lock.lock() {
        if let Some(prev) = guard.take() {
            prev.store(true, Ordering::SeqCst);
        }
    }

    let listener = TcpListener::bind("127.0.0.1:0")
        .map_err(|e| format!("Failed to bind OAuth loopback listener: {}", e))?;
    let addr = listener
        .local_addr()
        .map_err(|e| format!("Failed to read OAuth loopback address: {}", e))?;
    let _ = listener.set_nonblocking(true);

    let stop_flag = Arc::new(AtomicBool::new(false));
    if let Ok(mut guard) = flag_lock.lock() {
        *guard = Some(stop_flag.clone());
    }

    let app_handle = app.clone();
    std::thread::spawn(move || {
        let started = Instant::now();
        while !stop_flag.load(Ordering::SeqCst) && started.elapsed().as_secs() < 300 {
            match listener.accept() {
                Ok((mut stream, _)) => {
                    let mut buf = [0u8; 8192];
                    let n = stream.read(&mut buf).unwrap_or(0);
                    let req_str = String::from_utf8_lossy(&buf[..n]);
                    let first_line = req_str.lines().next().unwrap_or("");
                    let req_path = first_line.split_whitespace().nth(1).unwrap_or("/");

                    if req_path.starts_with("/auth/token") {
                        let qs = req_path.split_once('?').map(|x| x.1).unwrap_or("");
                        if !qs.is_empty() {
                            let deep_link = format!("apiopen://auth/callback?{}", qs);
                            if let Some(win) = app_handle.get_webview_window("main") {
                                let _ = win.set_focus();
                                let js = format!(
                                    "window.__apiOpenDispatchDeepLink && window.__apiOpenDispatchDeepLink({})",
                                    serde_json::to_string(&deep_link).unwrap_or_else(|_| "\"\"".to_string())
                                );
                                let _ = win.eval(&js);
                            }
                        }
                        let body = r#"{"ok":true}"#;
                        let resp = format!(
                            "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",
                            body.len(),
                            body
                        );
                        let _ = stream.write_all(resp.as_bytes());
                        stop_flag.store(true, Ordering::SeqCst);
                        break;
                    } else if req_path.starts_with("/auth/callback") {
                        let qs = req_path.split_once('?').map(|x| x.1).unwrap_or("");
                        let has_code = qs.contains("code=") || qs.contains("access_token=");
                        if has_code {
                            let deep_link = format!("apiopen://auth/callback?{}", qs);
                            if let Some(win) = app_handle.get_webview_window("main") {
                                let _ = win.set_focus();
                                let js = format!(
                                    "window.__apiOpenDispatchDeepLink && window.__apiOpenDispatchDeepLink({})",
                                    serde_json::to_string(&deep_link).unwrap_or_else(|_| "\"\"".to_string())
                                );
                                let _ = win.eval(&js);
                            }
                        }
                        let html = r#"<!doctype html>
<html>
<head><meta charset="utf-8"><title>Api-Open Login</title></head>
<body style="font-family:system-ui,sans-serif;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0;background:#0f172a;color:#f8fafc;">
  <div style="text-align:center;padding:24px;max-width:420px;border:1px solid #334155;border-radius:12px;background:#1e293b;">
    <h2 style="margin:0 0 8px;">Login Berhasil</h2>
    <p id="msg" style="margin:0;color:#cbd5e1;font-size:14px;">Mengembalikan sesi ke Api-Open Desktop...</p>
  </div>
  <script>
    (function () {
      var hash = window.location.hash ? window.location.hash.slice(1) : '';
      var search = window.location.search ? window.location.search.slice(1) : '';
      var combined = [search, hash].filter(Boolean).join('&');
      if (combined) {
        fetch('/auth/token?' + combined).then(function () {
          document.getElementById('msg').textContent = 'Berhasil! Anda dapat menutup tab ini dan kembali ke aplikasi Api-Open Desktop.';
        });
      } else {
        document.getElementById('msg').textContent = 'Selesai! Anda dapat menutup tab ini.';
      }
    })();
  </script>
</body>
</html>"#;
                        let resp = format!(
                            "HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",
                            html.len(),
                            html
                        );
                        let _ = stream.write_all(resp.as_bytes());
                        if has_code {
                            stop_flag.store(true, Ordering::SeqCst);
                            break;
                        }
                    } else {
                        let _ = stream.write_all(b"HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\nConnection: close\r\n\r\n");
                    }
                }
                Err(ref e) if e.kind() == std::io::ErrorKind::WouldBlock => {
                    std::thread::sleep(std::time::Duration::from_millis(25));
                }
                Err(_) => break,
            }
        }
    });

    Ok(serde_json::json!({
        "ok": true,
        "callbackUrl": format!("http://127.0.0.1:{}/auth/callback", addr.port())
    }))
}

#[tauri::command]
fn window_minimize(window: tauri::Window) {
    let _ = window.minimize();
}

#[tauri::command]
fn window_toggle_maximize(window: tauri::Window) -> bool {
    if window.is_maximized().unwrap_or(false) {
        let _ = window.unmaximize();
        false
    } else {
        let _ = window.maximize();
        true
    }
}

#[tauri::command]
fn window_close(window: tauri::Window) {
    let _ = window.close();
}

#[tauri::command]
fn window_is_maximized(window: tauri::Window) -> bool {
    window.is_maximized().unwrap_or(false)
}

#[tauri::command]
fn window_start_dragging(window: tauri::Window) {
    let _ = window.start_dragging();
}

#[tauri::command]
fn window_snap(
    window: tauri::Window,
    x_ratio: f64,
    y_ratio: f64,
    w_ratio: f64,
    h_ratio: f64,
) -> Result<(), String> {
    let monitor = window
        .current_monitor()
        .map_err(|e| e.to_string())?
        .ok_or_else(|| "No monitor found".to_string())?;
    let work = monitor.work_area();
    let _ = window.unmaximize();
    let x = work.position.x + (work.size.width as f64 * x_ratio).round() as i32;
    let y = work.position.y + (work.size.height as f64 * y_ratio).round() as i32;
    let w = (work.size.width as f64 * w_ratio).round().max(320.0) as u32;
    let h = (work.size.height as f64 * h_ratio).round().max(240.0) as u32;
    let _ = window.set_position(tauri::Position::Physical(tauri::PhysicalPosition::new(x, y)));
    let _ = window.set_size(tauri::Size::Physical(tauri::PhysicalSize::new(w, h)));
    Ok(())
}

#[tauri::command]
fn get_pending_deep_link() -> Option<String> {
    std::env::args()
        .skip(1)
        .find(|arg| arg.starts_with("apiopen://"))
}

#[tauri::command]
async fn save_file(default_name: Option<String>, content: String) -> Result<serde_json::Value, String> {
    let fname = default_name.unwrap_or_else(|| "export.json".to_string()).replace('"', "'");
    let output = if cfg!(target_os = "windows") {
        let script = format!(
            "Add-Type -AssemblyName System.Windows.Forms; $d = New-Object System.Windows.Forms.SaveFileDialog; $d.FileName = '{}'; if ($d.ShowDialog() -eq 'OK') {{ Write-Output $d.FileName }}",
            fname
        );
        Command::new("powershell.exe").args(["-NoLogo", "-NoProfile", "-Command", &script]).output()
    } else if cfg!(target_os = "macos") {
        Command::new("osascript")
            .args(["-e", &format!("POSIX path of (choose file name default name \"{}\")", fname)])
            .output()
    } else {
        Command::new("zenity")
            .args(["--file-selection", "--save", "--confirm-overwrite", "--filename", &fname])
            .output()
    };
    match output {
        Ok(out) if out.status.success() => {
            let p = String::from_utf8_lossy(&out.stdout).trim().to_string();
            if p.is_empty() {
                return Ok(serde_json::json!({ "canceled": true }));
            }
            fs::write(&p, content.as_bytes()).map_err(|e| e.to_string())?;
            Ok(serde_json::json!({ "canceled": false, "filePath": p }))
        }
        _ => Ok(serde_json::json!({ "canceled": true })),
    }
}

#[tauri::command]
async fn open_file(title: Option<String>) -> Result<serde_json::Value, String> {
    let prompt = title.unwrap_or_else(|| "Open File".to_string()).replace('"', "'");
    let output = if cfg!(target_os = "windows") {
        let script = format!(
            "Add-Type -AssemblyName System.Windows.Forms; $d = New-Object System.Windows.Forms.OpenFileDialog; $d.Title = '{}'; if ($d.ShowDialog() -eq 'OK') {{ Write-Output $d.FileName }}",
            prompt
        );
        Command::new("powershell.exe").args(["-NoLogo", "-NoProfile", "-Command", &script]).output()
    } else if cfg!(target_os = "macos") {
        Command::new("osascript")
            .args(["-e", &format!("POSIX path of (choose file with prompt \"{}\")", prompt)])
            .output()
    } else {
        Command::new("zenity")
            .args(["--file-selection", "--title", &prompt])
            .output()
    };
    match output {
        Ok(out) if out.status.success() => {
            let p = String::from_utf8_lossy(&out.stdout).trim().to_string();
            if p.is_empty() {
                return Ok(serde_json::json!({ "canceled": true }));
            }
            let content = fs::read_to_string(&p).map_err(|e| e.to_string())?;
            Ok(serde_json::json!({ "canceled": false, "filePath": p, "content": content }))
        }
        _ => Ok(serde_json::json!({ "canceled": true })),
    }
}

#[tauri::command]
fn encrypt_secret(plain: String) -> Result<String, String> {
    if cfg!(target_os = "windows") {
        let b64_in = {
            const TABLE: &[u8] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
            let bytes = plain.as_bytes();
            let mut out = String::new();
            for chunk in bytes.chunks(3) {
                let b0 = chunk[0] as usize;
                let b1 = if chunk.len() > 1 { chunk[1] as usize } else { 0 };
                let b2 = if chunk.len() > 2 { chunk[2] as usize } else { 0 };
                out.push(TABLE[b0 >> 2] as char);
                out.push(TABLE[((b0 & 3) << 4) | (b1 >> 4)] as char);
                out.push(if chunk.len() > 1 { TABLE[((b1 & 15) << 2) | (b2 >> 6)] as char } else { '=' });
                out.push(if chunk.len() > 2 { TABLE[b2 & 63] as char } else { '=' });
            }
            out
        };
        let script = format!(
            "Add-Type -AssemblyName System.Security; $bytes = [Convert]::FromBase64String('{}'); $enc = [System.Security.Cryptography.ProtectedData]::Protect($bytes, $null, [System.Security.Cryptography.DataProtectionScope]::CurrentUser); [Convert]::ToBase64String($enc)",
            b64_in
        );
        let out = Command::new("powershell.exe")
            .args(["-NoLogo", "-NoProfile", "-Command", &script])
            .output()
            .map_err(|e| e.to_string())?;
        if out.status.success() {
            return Ok(format!("dpapi:{}", String::from_utf8_lossy(&out.stdout).trim()));
        }
    }
    Ok(format!("plain:{}", plain))
}

#[tauri::command]
fn decrypt_secret(cipher: String) -> Result<String, String> {
    if let Some(rest) = cipher.strip_prefix("dpapi:") {
        if cfg!(target_os = "windows") {
            let clean = rest.trim().replace('\'', "");
            let script = format!(
                "Add-Type -AssemblyName System.Security; $enc = [Convert]::FromBase64String('{}'); $dec = [System.Security.Cryptography.ProtectedData]::Unprotect($enc, $null, [System.Security.Cryptography.DataProtectionScope]::CurrentUser); [Text.Encoding]::UTF8.GetString($dec)",
                clean
            );
            let out = Command::new("powershell.exe")
                .args(["-NoLogo", "-NoProfile", "-Command", &script])
                .output()
                .map_err(|e| e.to_string())?;
            if out.status.success() {
                return Ok(String::from_utf8_lossy(&out.stdout).trim_end_matches(&['\r', '\n'][..]).to_string());
            }
        }
    }
    if let Some(rest) = cipher.strip_prefix("plain:") {
        return Ok(rest.to_string());
    }
    Ok(cipher)
}

fn main() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            get_app_version,
            execute_http_request,
            run_shell_command,
            git_exec,
            local_db_query,
            select_folder,
            git_sync_write,
            git_sync_read,
            local_mock_start,
            local_mock_stop,
            mcp_stdio_call,
            window_minimize,
            window_toggle_maximize,
            window_close,
            window_is_maximized,
            window_start_dragging,
            window_snap,
            open_external,
            start_oauth_loopback,
            get_pending_deep_link,
            save_file,
            open_file,
            encrypt_secret,
            decrypt_secret,
            check_for_updates,
            download_and_install_update
        ])
        .run(tauri::generate_context!())
        .expect("error while running Api-Open V2 (Rust)");
}
