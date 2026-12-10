package instagram

const setupText = `FormSocial has no Instagram sign-in button in this version. You make a token yourself and paste it here.

1. The Instagram account you post from must be a professional account: business or creator. Switch it in the Instagram app under account type if it is not.
2. At developers.facebook.com create an app and add the Instagram use case, using "API setup with Instagram business login".
3. Give the app these two permissions: instagram_business_basic and instagram_business_content_publish.
4. In the app dashboard open Instagram, then "API setup with Instagram business login". Click "Generate token" next to the Instagram account, sign in to Instagram, and copy the token. A token made there lasts 60 days.
5. Paste the token as Access token. Paste the account's numeric ID as Instagram account ID, or leave it empty and press Check, which fills it in.
6. Set FORMSOCIAL_PUBLIC_URL to the public https address of FormSocial. Instagram fetches each image and video from that address; it cannot take an upload from FormSocial.
7. FormSocial renews the token when 10 days or fewer are left, each time the account is checked or used. A token that is not renewed within its 60 days stops working and cannot be renewed; then make a new one as in step 4.

About app mode: Meta says that while an app is in Development mode its posts can be seen only by people who have a role on the app. So for public posts the app has to be in Live mode. Meta's pages disagree on whether an app used only for your own business can go Live without App Review, so this is not confirmed. Before relying on it, make one test post and open it from an Instagram account with no role on the app. If others can see it, the setup is fine as it is. If they cannot, the app needs App Review before posts become public.

Images must be JPEG between 4:5 and 1.91:1, so the 9:16 size cannot be an image post. Videos go out as Reels; 9:16 fits best. Links in captions are not clickable on Instagram. Meta gives the daily limit as 100 posts in one place and 50 in another, so FormSocial stops at 50 a day.`

var unverified = []string{
	"Whether an app in Live mode with only Standard Access, used for your own business, can publish publicly visible posts without App Review. Meta's pages disagree; test one post first.",
	"Instagram's limit is given as 100 posts a day in one place and 50 in another; FormSocial plans for 50.",
	"The status field of a failed container is described only as an error subcode; its exact text is not shown, so FormSocial looks for the number in it.",
	"The /me example wraps user_id and username in a data list; FormSocial reads both that and a flat answer.",
	"Whether Instagram still fetches the file at publish time when a pending post is finished later, after FormSocial's 30 minute link has run out.",
	"That links in Instagram captions are not clickable is not stated on the pages read.",
	"API version v27.0 is the latest named on Meta's reference pages read on 28 November 2026.",
}
