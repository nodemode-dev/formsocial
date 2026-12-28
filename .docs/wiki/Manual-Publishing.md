# Manual: Publishing

Publish (Alt+Mod+4) sends a post's ready texts, with the right video or picture, to the accounts you added. FormSocial supports eight platforms: X, YouTube, Instagram, Threads, Reddit, Discord, Bluesky, and TikTok as a hand-off. No connector has been tried against a real platform by the maintainers; each was built from the platform's documented requests and answers, and what a platform's own pages do not state is marked unconfirmed on [[Publishing-Platforms]].

## Accounts

Publish's **Accounts** list (also Publish > Accounts... and Settings, Accounts) holds the accounts you publish to.

1. **Add an account**: the platform, the **Handle** (the name on the platform), a **Name in FormSocial**, and the **Sign-in details** that platform needs (tokens or keys you paste; FormSocial never shows saved values again).
2. For X and YouTube, press **Connect** to sign in on the platform's own page, then come back. In the desktop app and a browser it opens a new tab (allow pop-ups); on Android it opens a Custom Tab and finishes when you return to FormSocial.
3. Press **Check** (or Publish > **Check Accounts**) to make sure it works. Each account reads Working, Not checked, Expired or Failed.

Instagram and Threads fetch media from a link, so they need FormSocial reachable at a public https address (**Needs a public address**; see [[Deploying-on-a-Private-Server]]). Saving new sign-in details replaces everything kept for that account, including a sign-in made with Connect.

## Ready to publish

**Ready to publish** lists each post with texts marked Ready, and for each text the **Account** and the **File** it would send (the newest ready render with the voice-over, else the clip, else a picture). **Mark a text ready first** appears when none is. Only an approved or scheduled post can really be published. A change by anyone but the owner to its texts, title, clip or pictures, or a new render they start, sends it back to review. **Check** does not publish a copy Instagram or Threads prepared if the text has changed since or the post is back in review.

## Publishing

- **Preview...** opens Publish on the open post: what each platform would get and every problem, blocking ones first ("Working out what each platform would get...").
- **Publish Now...** (Shift+Mod+U, or the titlebar's Publish) publishes the ready texts of the open post, asking **Publish?** first.
- **Publish This Variant...** opens Publish on the post; press **Publish** beside the text you want to send.
- **Dry run** does the checks and any sign-in, sends nothing public, and records the result marked DRY RUN. Settings, Publishing, **Dry run every publish** makes every publish a dry run.
- **Schedule...** opens the post to set the time an approved post goes out (Post > Schedule...). At that time, while the server runs, FormSocial starts the recipes that wait for a post's publish time; the built-in one that renders and publishes is off until you turn it on in Recipes, so a scheduled post goes out by itself only once it is on ([[Manual-Recipes-and-Webhooks]]). **Unschedule** (Post menu) takes it back.

A result is Published (with its link), Pending (the platform is still processing a video; look at the account before posting again), Handoff, or Failed with one sentence saying why.

## Hand-offs

Where FormSocial cannot post for you (X without the paid API, which uses the compose link, and TikTok), the publication is a hand-off: **Post these by hand** shows the text to copy (**The text is copied.**), the file and the steps. Paste the **Address of the post** afterwards and **Save** so FormSocial knows it is out.

## History

**Publish History** lists every publish, dry run and hand-off as it happens, **All recent** or by post (**Find a post**).

## Who can publish

The owner always can. Settings, Publishing, **Let members publish** lets members press Publish too; members can always write, voice and review.

## Related

[[User-Manual]] · [[Manual-Settings]] · [[Publishing]] · [[Publishing-Platforms]]
