<div align="center">
        <img src="https://github.com/user-attachments/assets/4e753b87-3069-4a8f-824b-69fc910584c5" alt="Icon" />
    <br><br>
    <a href="https://github.com/kartFr/Asset-Reuploader/releases/latest"><img src="https://img.shields.io/github/downloads/kartfr/Asset-Reuploader/total?color=yellow" alt="Latest download" /></a>
    <a href="https://github.com/kartFr/Asset-Reuploader/releases/latest"><img src="https://img.shields.io/github/v/release/kartfr/Asset-Reuploader?color=yellow" alt="Latest release" /></a>
    <a href="https://discord.gg/XTEtUqPTat"><img src="https://img.shields.io/discord/1238572493925646347?label=discord&logo=discord&logoColor=white&color=yellow" alt="Discord" /></a>
    <a href="https://github.com/kartFr/Asset-Reuploader?tab=GPL-3.0-1-ov-file"><img src="https://img.shields.io/github/license/kartFr/Asset-Reuploader?color=yellow" alt="License" /></a>
</div>

#

Roblox asset reuploader using a [roblox plugin](https://create.roblox.com/store/asset/89096096219225/Asset-Reuploader) and go.

Intended to reupload assets since you are unable to use assets if another account owns them.

### Community

Join the [discord](https://discord.gg/XTEtUqPTat) and interact with the community. We have:

- Reuploader themes
- Reuploader support
- Coding support
- Early access to updates when supporting me
- Advertise your game/discord server

### Currently supported assets

- Animations
- Audio (paid, join discord)
- Meshes (paid)

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:6c9e3e92ffdebbcda725e75752dab7a37e39fcdcf9ac9bb718301d4c80485f51 -->

### Game passes

In the GamePass tab, add the original pass IDs and select **Recreate and replace**. <!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:f64caef48deb364744d911da1fe3a1ee71b1f27c0f96317b5f10c4e20e6eeb8e -->

For each selected ID found in scripts, string values, or numeric values, the companion creates a new pass in the current published experience and replaces the matching numbers. IDs with no references are skipped.

<!-- /coderabbit-ai-generated:v1 --> Review those references first: the same number may also be used for another purpose.

New passes copy the name, description, and available icon thumbnail. They start off sale; configure their price and sales settings in Creator Hub. Purchases of the original pass do not transfer to the new pass. If creation reports an unknown outcome, check Creator Hub before retrying to avoid duplicates. Use a plugin and companion built from the same version.

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:2f2bb04892e4d7b5dbedef11973903866917e05a98ce543ff48863e5cef3daac -->

### Upload dashboard

With the companion running, open **http://localhost:38073/ui** (use your configured port if different). The dashboard shows the asset type, current batch, progress, replacement count, and recent activity. Start uploads in Roblox Studio as usual.

Large requests keep the existing 512 KiB transport chunks and 64 MiB request limit. The companion processes up to 5,000 IDs per batch. Identical animation files share one upload within a run, and animation pacing slows down on Roblox rate limits. Studio retries temporary polling failures and acknowledges each received page. Animation and game pass results are applied together so one replacement cannot overwrite another.

Use the plugin and companion from the same build to get retryable result delivery. The dashboard and companion listen only on the local computer.

<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:14dff61c0481c1d8e205f56fc97f5bc86c536e0ae04770ee9d70788b7ddff798 -->

### Animation speed

The companion defaults to `animation_speed=balanced`. To change it, edit `config.ini` next to the companion and restart it.

| Preset | Metadata requests/min (start → cap) | Upload starts/min (start → cap) | Concurrent uploads |
| --- | ---: | ---: | ---: |
| `gentle` | 100 → 100 | 420 → 420 | 24 |
| `balanced` | 200 → 300 | 480 → 600 | 24 |
| `fast` | 300 → 600 | 600 → 900 | 32 |

These are companion pacing settings. Roblox can throttle at lower rates. If throttling slows your run, switch to a lower preset. This setting applies to animations.

## Contributing

<!-- /coderabbit-ai-generated:v1 -->

<!-- /coderabbit-ai-generated:v1 -->

<!-- /coderabbit-ai-generated:v1 -->

ALL contributions are welcome. Feel free to make a pull/fork at any time. Please read the [contribution guide](https://github.com/kartFr/Asset-Reuploader/blob/main/CONTRIBUTING.md).

The [discord](https://discord.gg/XTEtUqPTat) does have a dedicated suggestions channel. If you do have a feature request please do put it in there. But, you do have free will, so choose whichever.

If you do need help with anything from stupid questions(pls no) to setting up a fork feel free to DM me on discord, my tag is alekfart.

## License

Copyright (c) 2024, kartFr

Licensed under the [GPL-3.0](https://github.com/kartFr/Asset-Reuploader/blob/main/LICENSE.txt) license.
