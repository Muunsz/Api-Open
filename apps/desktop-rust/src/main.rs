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
struct HttpExecutePayload {
    method: String,
    url: String,
    headers: Option<HashMap<String, String>>,
    body: Option<serde_json::Value>,
    timeout_ms: Option<u64>,
    follow_redirects: Option<bool>,
    verify_ssl: Option<bool>,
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
fn get_app_version() -> String {
    env!("CARGO_PKG_VERSION").to_string()
}

#[tauri::command]
async fn execute_http_request(payload: HttpExecutePayload) -> Result<HttpExecuteResult, String> {
    let method = reqwest::Method::from_bytes(payload.method.trim().to_uppercase().as_bytes())
        .map_err(|e| format!("Invalid HTTP method: {e}"))?;
    let timeout = std::time::Duration::from_millis(payload.timeout_ms.unwrap_or(15_000).min(60_000));

    let redirect_policy = if payload.follow_redirects.unwrap_or(true) {
        reqwest::redirect::Policy::limited(10)
    } else {
        reqwest::redirect::Policy::none()
    };

    let client = reqwest::Client::builder()
        .timeout(timeout)
        .redirect(redirect_policy)
        .danger_accept_invalid_certs(!payload.verify_ssl.unwrap_or(true))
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
            open_external,
            start_oauth_loopback
        ])
        .run(tauri::generate_context!())
        .expect("error while running Api-Open V2 (Rust)");
}
