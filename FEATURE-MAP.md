# HataBan 機能地図（FEATURE-MAP）

この文書は、バグ報告や「あの機能」という言及から該当箇所へ辿り着くための地図である。
値は全てこの文書の更新時点のコードから実測した。裏が取れない数字は「未確認」と明記する。

構成: 単一バイナリ（`main.go`）が Web UI（`web/index.html` を embed）と HTTP API を持ち、
割り振りの核は `internal/plan` パッケージにある。データは端末内の JSON 1ファイルのみ。

## 1. 機能一覧

### 1.1 起動と CLI（`main.go`: `main` / `cliExport` / `printUsage`）

| 入口 | 識別子 | 備考 |
|---|---|---|
| Web UI 起動（引数なしでも同じ） | `hataban serve` | 既定動作。`serve()` が 127.0.0.1 の 8791〜8800 を順に試し、空きポートで起動してブラウザを開く（`openBrowser`） |
| 当番表を CSV で書き出す | `hataban export csv [file]` | ファイル名省略時は標準出力。実体は `plan.ExportCSV` |
| 当番表を iCalendar で書き出す | `hataban export ics [file]` | 実体は `plan.ExportICS` |
| バージョン表示 | `hataban version`（`-version` / `--version` も可） | `version = "0.1.0"` を表示 |

起動済み判定: 同じポートで応答するページにマーカー文字列 `HATABAN-APP`（定数 `marker`）が
含まれれば自アプリとみなし、ブラウザを開いて終了する（`isOurServer`）。

### 1.2 Web UI（`web/index.html`、要素 id と担当関数）

画面は4節構成（`sec-settings` / `sec-spots` / `sec-roster` / `sec-result`）。
API 呼び出しは共通関数 `api(path, body)` に集約されている。

| 機能 | 到達方法 | 識別子 | 備考 |
|---|---|---|---|
| 用途の選択（旗当番／お迎え当番） | 節1のセレクト | `purpose`、`applyPurpose` / `purposeOf` / `dutyLabel` | 値 `flag` / `pickup`（`plan.PurposeFlag` / `PurposePickup`）。見出しは `duty-title` / `duty-intro` / `duty-heading` に反映 |
| 期間の設定 | 節1の日付入力 | `start` / `end` | 対象日は平日（月〜金）から祝日と休業日を除いた日（`plan.SchoolDays`） |
| 下校時刻の入力（お迎え当番のみ） | 節1、用途が pickup の時だけ表示 | `dismissal-block` / `dismissal-list`、`collectDismissal` / `renderDismissal` | 日ごとに任意入力。形式は `15:04`（ゼロ埋め必須、`Plan.Validate` が検証） |
| 休業日の追加・削除 | 節1の入力＋追加ボタン | `dayoff-input` / `dayoff-add` / `dayoff-list`、`renderDaysOff` | 学校独自の休業日用。祝日は自動計算されるので不要 |
| 地点の追加・削除 | 節2の入力＋追加ボタン | `spot-input` / `spot-add` / `spot-list`、`renderSpotList` | 上限 100 件（後述） |
| 名簿の行編集 | 節3の表に行追加・直接編集 | `roster-table` / `roster-body` / `row-add`、`renderRoster` / `collectRow` / `collectEditors` / `syncEdit` | 世帯ごとに名前・班・担当地点・不可曜日。地点未チェックは「どの地点でも可」 |
| 名簿の貼り付け取り込み | 節3のテキストエリア＋取り込みボタン | `import-text` / `import-btn` / `import-msg` | タブ区切り／カンマ区切り、列順は 世帯名・班・担当地点・不可曜日。実体は `plan.ParseImport`、API は `POST /api/import`。重複名はスキップして報告、読めない行も報告される |
| 名簿・設定の保存 | 節3下のボタン | `save-btn`、`save` 関数 | `POST /api/save`。割り当て結果は保持される |
| 割り振りの生成 | 「割り振りを生成する」ボタン | `generate-btn` | `POST /api/generate`。実体は `plan.Generate` |
| 結果の表示 | 節4 | `tables` / `problems` / `counts`、`renderResult` | 割り当てできなかった枠は理由つきで `problems` に表示。世帯別の担当回数は `counts`（`Plan.Counts`） |
| 割り当ての手直し | 節4の表のプルダウン | `select[data-date][data-spot]` の change | `POST /api/reassign`。実体は `Plan.Reassign`。制約違反は理由を表示して拒否。空欄を選ぶと未割り当てに戻る |
| 印刷（A4） | 節4のボタン | `onclick="window.print()"` | `@media print` で編集用 UI を隠し、名前のみ表示に切り替える |
| CSV ダウンロード | 節4のボタン | `csv-btn` | `GET /api/export.csv`（ファイル名 `hataban.csv`） |
| カレンダー ダウンロード | 節4のボタン | `ics-btn` | `GET /api/export.ics`（ファイル名 `hataban.ics`） |
| メッセージ表示 | 各節 | `main-msg` / `import-msg`、`setMsg` | エラーはサーバーの理由文がそのまま表示される |

### 1.3 HTTP API（`main.go`: `server.routes`、全て `localhostGuard` 配下）

| メソッドとパス | 処理 | 備考 |
|---|---|---|
| `GET /` | embed した `web/index.html` を返す | `//go:embed web/index.html`（変数 `indexHTML`） |
| `GET /api/state` | `buildState`（計画＋対象日一覧＋回数）を JSON で返す | 読み込みのたびに `Store.Load` する |
| `POST /api/save` | 名簿・地点・期間を保存 | `Plan.Normalize` → `ValidateRosterBounds` → `Plan.Validate` → `Store.Save` |
| `POST /api/import` | 貼り付け名簿を取り込む | 行数（正常＋エラー）が `MaxHouseholds` を超えると 400 |
| `POST /api/generate` | 割り振りを生成して保存 | `plan.Generate` |
| `POST /api/reassign` | 1枠の担当を変更 | `Plan.Reassign` |
| `GET /api/export.csv` | CSV を添付で返す | `plan.ExportCSV` |
| `GET /api/export.ics` | ICS を添付で返す | `plan.ExportICS` |

守り: `localhostGuard` は Host がループバック名（`127.0.0.1` / `::1` / `localhost`）以外の
リクエストを 403 にし、状態変更メソッドでは Origin があれば Host と完全一致を要求する。
リクエスト JSON の読み取り上限は `maxJSONBodyBytes` = 1 MiB（`decodeBoundedJSON`）。

### 1.4 核ロジック（`internal/plan` パッケージの公開識別子）

| 機能 | 識別子 | 備考 |
|---|---|---|
| データ型 | `Plan` / `Household` / `Settings` / `Assignment` / `Unassigned` / `Count` / `Store` | `Plan` が文書全体（名簿・地点・設定・割り当て・未割り当て） |
| 割り振り生成 | `Generate`（`assign.go`） | 制約（担当地点・不可曜日・同日1地点まで）を満たす中で担当回数の少ない世帯を優先。埋まらない枠は二部マッチングの増加路で組み替えを試し（内部関数 `augment`）、それでも無理な枠だけ理由つきで `Unassigned` に残す |
| 対象日の列挙 | `SchoolDays` | 平日 − 祝日 − 休業日 |
| 祝日計算 | `HolidaysIn` / `HolidayName` / `IsHoliday`（`holidays.go`） | 国民の祝日を規則計算。振替休日・国民の休日にも対応。春分・秋分は近似式（1980〜2099 年有効、README 注記） |
| 検証 | `Plan.Validate` / `ValidateRosterBounds` | 名前の重複は空白と全角・半角の違いを吸収したキー（`HouseholdNameKey`）で判定 |
| 手直し | `Plan.Reassign` | 生成と同じ制約で検証し、違反は理由つきで拒否 |
| 回数集計 | `Plan.Counts` | 名簿順。名簿から外れた世帯の分は末尾に名前順で追加 |
| 貼り付け解析 | `ParseImport`（`import.go`） | 先頭行が「世帯名」「名前」「氏名」なら見出しとして読み飛ばす。不可曜日に曜日文字以外が混ざる行は読めない行として報告 |
| CSV 出力 | `ExportCSV`（`export.go`） | UTF-8 BOM つき、列は 日付・曜日・地点・担当世帯。下校時刻が効く日がある場合のみ「下校時刻」列を追加。数式インジェクション対策に `neutralizeCSVCell` |
| ICS 出力 | `ExportICS`（`export.go`） | 1枠1イベント。未割り当ては「未定」。下校時刻のある日はその時刻から30分の予定、それ以外は終日。内容行は RFC 5545 §3.1 に従い 75 オクテットで折り返す |
| 保存・読み込み | `Store.Load` / `Store.Save` / `OpenStore` / `DataDir`（`store.go`） | 保存は一時ファイル＋rename の原子的書き込み。Load は保存内容を全検証し、壊れたファイルは理由つきで拒否 |
| 日付・曜日 | `ParseDate` / `WeekdayJP` | 日付形式は `2006-01-02`、曜日は1文字（日月火水木金土） |
| 用途 | `Settings.DutyLabel` / `Settings.DismissalTime` | 下校時刻は pickup の時だけ効く（flag では時刻データがあっても出力は従来どおり） |

## 2. 核の流れ（最初の成功まで）

以下はコードと README から数えた**設計上の値**。実機ブラウザでの通し操作の実測は**未検証**。

| # | 操作 | 識別子 |
|---|---|---|
| 1 | `./hataban` を実行（ブラウザが自動で開く） | `serve` / `openBrowser` |
| 2 | 用途を選ぶ（旗当番なら既定のまま、操作なし） | `purpose` |
| 3 | 開始日と終了日を入れる | `start` / `end` |
| 4 | 地点を入力して追加する | `spot-input` / `spot-add` |
| 5 | 名簿を入れる（行編集、または貼り付け＋取り込み） | `roster-body` / `row-add`、または `import-text` / `import-btn` |
| 6 | 「名簿・設定を保存」を押す | `save-btn` → `POST /api/save` |
| 7 | 「割り振りを生成する」を押す | `generate-btn` → `POST /api/generate` |
| 8 | 結果を確認する（割り当て表・未割り当て理由・回数） | `tables` / `problems` / `counts` |
| 9 | 出力する（印刷 / CSV / ICS のいずれか） | 印刷ボタン / `csv-btn` / `ics-btn` |

## 3. 上限と定数

全て `internal/plan/plan.go` の定数と `main.go` の定数から実測。

| 項目 | 値 | 識別子・場所 |
|---|---|---|
| 世帯数 | 1000 件まで | `MaxHouseholds` |
| 地点数 | 100 件まで | `MaxSpots` |
| 世帯ごとの担当地点数 | 100 件まで | `MaxSpots`（地点一覧の最大件数から導出） |
| 世帯ごとの不可曜日数 | 7 件まで | `MaxUnavailableDays`（曜日の数から導出） |
| 名前・班名・地点名の長さ | 200 文字まで | `MaxTextRunes` |
| 当番表のエントリ数（割り当て＋未割り当て） | 100000 件まで | `MaxDutyEntries`。生成時・保存時・読み込み時の全てで検査 |
| 期間の長さ | 7320 日（366日×20年）まで | `MaxPeriodDays` |
| 休業日の件数 | 7320 件まで | `MaxPeriodDays`（期間の最大日数から導出） |
| 下校時刻の件数 | 7320 件まで | `MaxPeriodDays`（期間の最大日数から導出） |
| API リクエスト JSON | 1 MiB まで | `maxJSONBodyBytes`（`main.go`） |
| 待ち受けポート | 127.0.0.1 の 8791〜8800 を順に試行 | `serve()` |
| データファイル形式 | version 1（0＝版数なしの旧形式も受理、2以上と負数は拒否） | `fileFormat.Version`（`store.go`） |
| ICS の時刻つき予定の長さ | 下校時刻から 30 分 | `ExportICS` |
| ICS の内容行の物理行長 | 75 オクテットまで（長い論理行は CRLF＋空白1文字で継続） | `writeICSLine`（`export.go`） |
| アプリの版数 | 0.1.0 | `version`（`main.go`） |

データの置き場所: 環境変数 `HATABAN_DATA_DIR` があればそのフォルダ、無ければ
`os.UserConfigDir()` 配下の `HataBan/hataban.json`（`DataDir` / `OpenStore`）。
OS ごとの実パスは README「データの置き場所」参照（実機での確認は未検証）。

## 4. 確かめ方

- テスト全走: `go test ./...`（Go 1.24.11、2026-12-20 実測でテスト関数94件・
  サブテスト込み164件 PASS / 0 FAIL）
- API 一覧の数え直し: `grep -o '"\(GET\|POST\) [^"]*"' main.go | sort -u`（8件）
- UI 要素の数え直し: `grep -o 'id="[^"]*"' web/index.html | sort -u`（32件）
- 上限値の数え直し: `grep -n 'Max[A-Za-z]* *=' internal/plan/plan.go`
- 公開識別子の数え直し: `grep -hoE '^func [A-Z]' internal/plan/*.go` など
- 起動の目視確認: `./hataban` でブラウザが開き、節1〜4が表示されること。
  2つ目の起動では「already running」と表示され既存画面が開くこと（`isOurServer`）

## 確かめ方

### テスト/検証コマンド
```bash
go test ./...    # 全テスト（2026-12-21 実測: 全パッケージ ok）
```
