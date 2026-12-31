# dmgbuild settings. Keep the arrow between the two icons at both scales.
format = "UDZO"
filesystem = "APFS"
files = [defines["app"]]
symlinks = {"Applications": "/Applications"}
icon = defines["app"] + "/Contents/Resources/WinRei.icns"
background = defines["background"]
window_rect = ((180, 220), (540, 320))
icon_size = 112
text_size = 14
icon_locations = {"WinRei.app": (128, 136), "Applications": (412, 136)}
# Keep support files below the installation instructions even when Finder
# shows hidden files. Normal Finder settings hide both entries.
icon_locations.update({".background.tiff": (128, 390), ".VolumeIcon.icns": (412, 390)})
