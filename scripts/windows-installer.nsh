; The Windows installer that mygo build makes includes this file (mygo.json:
; windows.installerInclude). Uninstalling Hibi removes the entry that opens
; it at login, which mygo.App.SetOpenAtLogin writes under the app's
; identifier, so Windows does not look for a Hibi that is gone. Installing a
; new version does not run the uninstaller, so the entry stays then.
; todos.md and settings.json stay too.
!macro customUnInstall
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "io.github.uncertaintydeterminesyou4ndme.hibi"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run" "io.github.uncertaintydeterminesyou4ndme.hibi"
!macroend
