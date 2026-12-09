# Social profile images

| File | Size | Use |
|------|------|-----|
| `profile.png` | 1000×1000 | Profile picture everywhere (the mark sits inside the circle crop) |
| `cover-x.png` | 1500×500 | X / Twitter header |
| `cover-linkedin.png` | 1584×396 | LinkedIn company page cover |
| `cover-facebook.png` | 1640×624 | Facebook page cover |

The covers keep everything centred, because networks crop the sides on mobile and put the profile picture over the bottom-left corner.

They are generated from the logo mark (`clients/web/public/brand/mark.svg`) and the brand colours. To change them, edit `clients/web/scripts/social-assets.mjs` and rerun:

```sh
cd clients/web && node scripts/social-assets.mjs
```
