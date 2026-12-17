# Manual: Posts

A post is one idea: a title, a caption, an app and series it belongs to, its clips and pictures, a status and a publish time. Each post has one text per platform (a **variant**), with its own label, link and count. Posts (Alt+Mod+1) is where you write them.

## The post list

Posts shows every post with its **Title**, **Status**, **Platforms**, **Clips** and when it was **Updated**. Filter by **Every app** and **Every series**, or Edit > Find Posts (Shift+Mod+F). **Load more** shows older posts. Open a post with a click, or File > Open Post... (Mod+O).

## Making a post

- **New Post** (Alt+Mod+N, File menu, or Home): a **Title**, an app and a series, then **Create post**.
- **Drop video or picture files** on Posts to start a post from them.
- **File > Duplicate Post**: a copy that starts as a draft.

## The post editor

- **Title**, **Caption**, **Series**, the app (**No app** if none), and **Publish at**.
- Changes save as you type: the line under the title reads Saving..., All changes saved, or Unsaved changes. **File > Save Version** (Mod+S) saves now and says whether everything is saved.
- **The status row** shows the post's state and the moves it can make: Ask for review, Approve, Back to draft, Schedule, Mark as published, Archive. A post moves Draft, In review, Approved, Scheduled, Published, and can be archived from any of them and brought back to draft. Scheduling needs a publish time in the future.
- **Post > Schedule...** and **Unschedule**, **Archive Post**, **Restore** (an archived post), and **Edit > Delete Post...** (asks first).

## Variants: one text per platform

Each variant is the wording for one platform, with an optional link and a **Label** to tell two versions for the same platform apart.

- **Add a variant for** a platform, or **Post > Platforms...** / **New Variant** (Alt+Mod+V). **Duplicate Variant** and **Delete Variant** act on the current one.
- The count under each text is measured the way that platform counts (X counts a link as 23, Bluesky counts graphemes, and so on; [[Posts-and-Review]] has the table). **Post > Check Lengths** says whether every variant fits.
- **Ready** marks a text ready to publish; a published one shows **Published:** with its link.
- For X, the link copy button copies the post's compose link.

## Clips and pictures

**Clips** lists the videos and pictures attached to the post. Drop files on it, or **Attach from the media library** (Videos, Pictures, **Load more**). **Take it off** removes one from the post (the file stays in the library). A post can carry its video in several sizes, and Audio renders each one ([[Manual-Audio]]).

## Importing and connected folders

**File > Connect a Folder...** or **Import...** (Mod+I) opens **Import and connect**. Only the owner can import from the server.

| Kind | Choose | What it makes |
| --- | --- | --- |
| Social posts folder | The folder with one folder per post or series, each with clips and a caption.txt file | A post per folder, its clips and pictures attached |
| Voice-over scripts | The scripts Markdown file | A timed script per post |
| X post kit | The post kit HTML file | An X variant per post in the kit |

Connect the social posts folder first: scripts and the kit attach to the posts it makes. **Choose...** opens the desktop app's own picker; in a browser, type the full path on the computer that runs the server. With **Keep it in sync** on, the source is imported at once and again within about 30 seconds of any change; the **Connected** list shows each source with **Sync now** and **Disconnect** (the posts it brought in stay). With it off, the button says **Import once**. Each import reports what was added, **Skipped** and **Warnings**.

## Exports

File > Export: **Post as JSON** (the post with its variants) and **Captions as Text** (the caption and every variant). In the desktop app and a browser they download; on Android the save sheet asks where. Audio as WAV, Audio as MP3 and Video as MP4 are greyed out in v0.9.1; download a render from Audio's Renders list instead.

## Related

[[User-Manual]] · [[Manual-Audio]] · [[Manual-Review]] · [[Posts-and-Review]]
