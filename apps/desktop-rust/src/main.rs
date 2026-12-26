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

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct HttpExecutePayload {
    method: String,
    url: String,
    headers: Option<HashMap<String, String>>,
    body: Option<String>,
    timeout_ms: Option<u64>,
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

    let client = reqwest::Client::builder()
        .timeout(timeout)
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
        if let Some(body) = payload.body {
            if !body.is_empty() {
                req = req.body(body);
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
            window_start_dragging
        ])
        .run(tauri::generate_context!())
        .expect("error while running Api-Open V2 (Rust)");
}
