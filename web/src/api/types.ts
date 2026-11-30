export const ROUTES = {
  posts: "/api/posts",
  media: "/api/media",
  scripts: "/api/scripts",
  importer: "/api/import",
  speech: "/api/elevenlabs",
  voice: "/api/voice",
  render: "/api/render",
  accounts: "/api/accounts",
  settings: "/api/settings",
  review: "/api/review",
  agents: "/api/agents",
  dock: "/api/dock",
  jobs: "/api/jobs",
  events: "/api/events",
  auth: "/api/auth",
} as const;

export const TOPICS = ["job", "post", "take", "render", "review", "asset", "publication", "run", "hook", "source"] as const;
export type Topic = (typeof TOPICS)[number];

export type PostStatus = "draft" | "in_review" | "approved" | "scheduled" | "published" | "archived";
export type TakeKind = "voice" | "sfx" | "music";
export type JobStatus = "queued" | "running" | "done" | "failed" | "cancelled";

export interface Principal { user_id: string; name: string; role: "owner" | "member"; via: string }

export interface App { id: string; name: string; category: string; spoken: string; position: number }

export interface Variant {
  id: string; post_id: string; platform: string; label: string; body: string; link: string; asset_id: string;
  status: "draft" | "ready" | "published" | "failed"; remote_id: string; remote_url: string; published_at: number;
  position: number; rev: number; updated_at: number; count: number; limit: number;
}

export interface Asset {
  id: string; kind: "video" | "image" | "audio"; name: string; mime: string; bytes: number; sha256: string;
  width: number; height: number; aspect: string; duration_ms: number; fps: number; vcodec: string; acodec: string;
  has_audio: boolean; source: string; created_at: number; role?: string;
}

export interface Post {
  id: string; app_id: string; series: string; title: string; caption: string; status: PostStatus; publish_at: number;
  rev: number; created_by: string; created_at: number; updated_at: number; variants?: Variant[]; assets?: Asset[];
}

export interface PostPatch { rev: number; app_id?: string; series?: string; title?: string; caption?: string; publish_at?: number }

export interface PlatformSpec { id: string; name: string; text_limit: number; link_cost: number; aspects: string[]; handle: string; url: string; posting: string }

export interface Beat { id: string; script_id: string; position: number; start_ms: number; end_ms: number; on_screen: string; line: string; take_id: string }

export interface Script {
  id: string; post_id: string; seq: number; number: string; title: string; length_ms: number; full_read: string;
  voice_id: string; model_id: string; status: "proposed" | "approved" | "voiced" | "rendered"; rev: number; beats: Beat[];
}

export interface VoiceSettings { stability?: number; similarity_boost?: number; style?: number; speed?: number; use_speaker_boost?: boolean }

export interface Voice { id: string; name: string; category: string; labels: Record<string, string>; preview_url: string; settings: VoiceSettings; favourite: boolean }

export interface Model { id: string; name: string; max_characters: number; can_speak: boolean; can_set_speed: boolean }

export interface Subscription {
  tier: string; status: string; credits_used: number; credits_limit: number; credits_left: number; resets_at: number;
  speech_parallel: number; music_parallel: number; sfx_parallel: number; music_allowed: boolean;
}

export interface CharTime { c: string; s: number; e: number }

export interface Take {
  id: string; kind: TakeKind; script_id: string; beat_id: string; post_id: string; asset_id: string; prompt: string;
  voice_id: string; model_id: string; alignment?: CharTime[]; duration_ms: number; window_ms: number; overrun_ms: number;
  request_id: string; cost_credits: number; status: "pending" | "ready" | "failed" | "rejected" | "chosen"; error: string;
  created_by: string; created_at: number;
}

export interface TakeOptions { voice_id: string; model_id: string; settings?: VoiceSettings; fit: boolean; seed?: number }

export interface MixLayer { take_id: string; kind: TakeKind; start_ms: number; gain_db: number; fade_in_ms: number; fade_out_ms: number; duck: boolean; loop: boolean }

export interface Mix { id: string; post_id: string; script_id: string; layers: MixLayer[]; duck_db: number; target_lufs: number; peak_db: number; rev: number }

export interface Render {
  id: string; post_id: string; mix_id: string; source_asset_id: string; output_asset_id: string;
  status: "pending" | "running" | "ready" | "failed"; error: string; job_id: string; created_at: number; finished_at: number;
}

export interface Review { id: string; post_id: string; requested_by: string; reviewer_id: string; state: "open" | "approved" | "changes_requested" | "withdrawn"; note: string; created_at: number; decided_at: number }

export interface Comment { id: string; post_id: string; target_kind: "post" | "variant" | "beat" | "take" | "render"; target_id: string; parent_id: string; author_id: string; body: string; resolved: boolean; created_at: number }

export interface Account { id: string; platform: string; handle: string; label: string; meta: Record<string, string>; state: "unchecked" | "ok" | "expired" | "failed"; checked_at: number }

export interface Job { id: string; kind: string; payload: string; status: JobStatus; progress: number; note: string; result: string; error: string; created_by: string; created_at: number; started_at: number; finished_at: number }

export interface DictionaryRule { find: string; say: string; case_sensitive: boolean }

export interface ImportReport { apps: number; posts: number; variants: number; assets: number; scripts: number; beats: number; skipped: string[]; warnings: string[] }

export interface ApiFailure { code: string; message: string }
