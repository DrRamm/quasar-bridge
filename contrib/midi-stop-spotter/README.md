# Сборка для Миди на базе Quasar Bridge v0.8.2

Эта ветка собирает локальный «стоп» во время озвучки ChatGPT, быстрые «тише», «громче» и «следующий» и локальный путь команд HA. Успешные действия HA могут завершаться без реплики и повторного прослушивания. «Спокойной ночи» добавляет установку громкости 5% к прежнему маршруту.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
  -ldflags '-s -w -X quasarbridge/internal/update.Version=0.8.2+local-lights.11' \
  -o quasar-bridge ./cmd/quasar-bridge
zig cc -target arm-linux-gnueabihf.2.36 -O2 -Wall -Wextra -Werror -s \
  contrib/midi-stop-spotter/main.c -ldl -o midi-stop-spotter
```

Мост работает в arm64, а утилита коротких команд использует armhf-библиотеки прошивки Миди. Положите утилиту на колонку и укажите абсолютный путь в `QUASAR_LOCAL_STOP_SPOTTER`. Утилита использует системную модель команд. Для локальной калибровки «тише» можно создать копию `flags.txt` в `/data/opt/quasar-bridge/volume-spotter-model`, оставить ссылки на штатные `words.txt` и `acoustic_model.nnet` и изменить 17-й элемент `thresholds` и `subthresholds` с `0.513` на `0.32`, если номер слова «тише» в `words.txt` равен 17. Системные файлы менять для этого не нужно.

Для изменения уровня нужен [station-volume](https://github.com/Yandex-Station-Universal-Repo/station-volume/tree/045ea1267b1bb87eb2179e3b294bcb7f24fe254e). Соберите его `native-volume` для `linux/arm64` по инструкции проекта и установите рядом с `station-volume.sh`, который ожидает его в `bin/`. Проверьте `station-volume.sh check-write` на своей Миди. Путь к оболочке задаётся `QUASAR_LOCAL_VOLUME_TOOL`. Секреты HA и ChatGPT задаются отдельно в локальной конфигурации.

Существующий компонент `voice_normalizer` в HA может зарегистрировать [обработчик](../home-assistant/voice_normalizer_bridge.py). Поместите его в каталог компонента как `bridge.py` и вызовите `register_bridge_service(hass)` из `async_setup`. Компонент должен предоставлять `strict.resolve`, `conversation.async_apply_result` и `const.DOMAIN`. Включите `QUASAR_LOCAL_LIGHTS=1` для этого сервиса и `QUASAR_HOME_SILENT_ACTIONS=1` для беззвучного завершения успешных действий.
