# Rock Navigator

A map of rocks for miners in Star Citizen (Windows and Linux). [По-русски](README.ru.md)

1. Start `RockNavigator.exe`, on Linux `RockNavigator.bin` (`chmod +x RockNavigator.bin`). An icon appears in the tray, a map appears over the game.
2. In the game choose the window mode "Borderless", open the console (`~`) and enter `r_DisplayInfo 2`.
3. Scan rocks. A rock is saved by itself, with a short sound.

| Keys | Action |
| --- | --- |
| Alt+Insert | route through all deposits; clears it when a deposit or a route is chosen |
| Alt+', Alt+PageDown | next deposit in the list |
| Alt+; | previous one; past the end of the list nothing is chosen |
| Alt+PageUp | base at the ship |
| Alt+Home | route to the base |
| Alt+Shift+R | clear the route or the choice |
| Alt+Delete | the deposit nearby is mined: remove it; again within 10 seconds: bring it back |
| Alt+End | show or hide the map over the game |

An arrow at the border of the brackets, the brackets themselves and a green circle lead to the chosen deposit. There are none closer than 3 km. Colours: green, on course; yellow, drifting off; red, moving away.
With `r_DisplayInfo 1` the shard is not known, so maps differ by place only, there is no circle, and the arrow needs a second of strafe while flying straight; repeat it after a roll.

The search in the window takes a resource, the least quality and the greatest mass: `bexalite 700 20000`. What is found is also what the game's map, the list and the route show. When a key can do nothing, the reason is shown over the game.

The rocks are kept in `%LOCALAPPDATA%\RockNavigator`, on Linux in `~/.local/share/rock-navigator`. Before a map is cleared, a copy of the base goes to the folder `backup`. The data of SCN Agent moves there at the first start.

Maps, points, the base's name, language and settings: tray icon, "Open". A point can be added by pasting a line from `/showlocation`.

## Build

`sh build.sh` (Go and Python 3). To try the reading on a picture of the whole game window: `RockNavigator.exe read picture.png`.
A new version: change `appVersion` in `main.go` and `RELEASE_NOTES.md`, push to `main`; GitHub makes the tag and the release itself.
