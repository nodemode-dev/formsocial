use std::collections::VecDeque;
use std::path::{Path, PathBuf};
use std::time::Duration;

pub const APP: &str = "FormSocial";
pub const ADDRESS_WAIT: Duration = Duration::from_secs(90);
pub const EXIT_WAIT: Duration = Duration::from_secs(1);
const LOG_NAME: &str = "formsocial-server.log";
const KEPT_LINES: usize = 200;
const TAIL_LINES: usize = 12;
const LINE_CHARS: usize = 300;

#[derive(Debug, PartialEq)]
pub enum Failure {
    NotStarted(String),
    Stopped(Option<i32>),
    TimedOut,
    Window(String),
}

#[derive(Default)]
pub struct Tail(VecDeque<String>);

impl Tail {
    pub fn push(&mut self, line: &str) {
        let clean: String = line.chars().filter(|c| !c.is_control()).take(LINE_CHARS).collect();
        if clean.trim().is_empty() {
            return;
        }
        if self.0.len() == KEPT_LINES {
            self.0.pop_front();
        }
        self.0.push_back(clean);
    }

    pub fn lines(&self) -> Vec<String> {
        self.0.iter().cloned().collect()
    }
}

pub fn sentence(failure: &Failure) -> String {
    match failure {
        Failure::NotStarted(reason) => format!("The {APP} server could not start: {reason}"),
        Failure::Stopped(Some(code)) => format!("{APP} could not start: its server stopped with code {code} before the window could open."),
        Failure::Stopped(None) => format!("{APP} could not start: its server stopped before the window could open."),
        Failure::TimedOut => format!(
            "{APP} could not start: it waited {} seconds for its server to say which address it serves on and that did not happen.",
            ADDRESS_WAIT.as_secs()
        ),
        Failure::Window(reason) => format!("{APP} could not open its window: {reason}"),
    }
}

pub fn message(failure: &Failure, lines: &[String], log: Option<&Path>) -> String {
    let mut text = sentence(failure);
    let last = &lines[lines.len().saturating_sub(TAIL_LINES)..];
    if !last.is_empty() {
        text.push_str("\n\nThe server's last lines:\n");
        text.push_str(&last.join("\n"));
    } else if matches!(failure, Failure::Stopped(_) | Failure::TimedOut) {
        text.push_str("\n\nThe server wrote nothing before that.");
    }
    if let Some(path) = log {
        text.push_str("\n\nThe server's log: ");
        text.push_str(&path.to_string_lossy());
    }
    text
}

pub fn keep(folder: &Path, lines: &[String]) -> Option<PathBuf> {
    if lines.is_empty() {
        return None;
    }
    std::fs::create_dir_all(folder).ok()?;
    let path = folder.join(LOG_NAME);
    let mut text = lines.join("\n");
    text.push('\n');
    std::fs::write(&path, text).ok()?;
    Some(path)
}
