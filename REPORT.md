# HataBan pristine 実測＋欠陥パターン棚卸し（第81波）REPORT

日付: 2026-12-18  
対象: `shizukutanaka/HataBan` / 基点 `909880c` / ブランチ `lane/hataban-pattern-sweep`

## 1. pristine 実測

基点 `909880c` に、レーン用の一時 probe を載せる前の pristine な状態で実測した。

実行環境:

- `go version go1.24.11 linux/amd64`（`~/tools/go124/bin/go`）
- `TMPDIR=$PWD/.lane-tmp`
- `GOCACHE=$PWD/.lane-tmp/gocache`
- `GOTMPDIR=$PWD/.lane-tmp/gotmp`

実行結果:

| 実測 | 結果 |
|---|---|
| `go test ./...` | `ok hataban`、`ok hataban/internal/plan` |
| `go test ./... -json` のテストイベント集計 | run 142 / pass 142 / fail 0 / skip 0 |
| トップレベルテスト数 | 85（root 23 + internal/plan 62） |

テストイベント数は `go test -json` の `run/pass/fail/skip` を数えたもので、サブテストとその親を含む。

## 2. パターン照合結果

区分は「当たった」＝実測で裏が取れた欠陥、「当たらなかった」＝確認手順を当てて欠陥を確認できなかったもの、「対象外」＝その欠陥型の成立する機能面が無いもの。今回、照合不能で「未検証」としたパターンは無い。

| パターン | 結果 | 照合内容 |
|---|---|---|
| P-01 読み込み経路が複数あり、片方だけ守りが直っている | 当たらなかった | 永続化データの読み込み入口は `Store.Load` に集約され、HTTP API と CLI export が同じ経路を使う。貼り付け import は保存前に `Normalize` / `ValidateRosterBounds` / `Validate` / `Save` を通る。バックアップ復元経路は無い。 |
| P-02 配列は検証するが要素は検証しない | 当たらなかった | 世帯名・班・地点の長さ、担当地点の登録済み確認、不可曜日 0..6、休業日・下校時刻の形式、当番表の日付・地点・世帯・理由を要素単位で検査している。今回直したのは要素検査の欠落ではなく件数上限の欠落。 |
| P-03 形の検証に深さ上限がない | 当たらなかった | 独自の再帰 JSON 走査は無い。割り振りの `augment` は再帰だが、呼び出しごとに未訪問スロットを消費するため深さは当日スロット数に Bounded である。永続化データと HTTP 保存経路では地点数上限 100 が先に効く。 |
| P-04 保存データの形を、読み込み入口で検証していない | 当たらなかった | `Store.Load` は空ファイル、JSON 不正、plan 欠落、版数、当番エントリ数、名簿 bounds、plan validation、当番表 validation を拒否理由つきで検査する。対応テストが pristine で全件 PASS。 |
| P-05 書き込み側の不変条件を、読み込み側が呼んでいない | 当たらなかった | `Save` は `validateWritable` で `Load` と同じ plan-level rule を同順で適用する。保存成功後に読めること、拒否時に既存ファイルが残ることを既存テストが確認している。 |
| P-06 バックアップは作るが、復元できることを確かめていない | 対象外 | バックアップ作成・復元機能が無い。 |
| P-07 生成ファイルの権限・属性が、複製や移動で伝播しない | 対象外 | 複製・バックアップ・テンプレート展開の経路が無い。データファイルと export ファイルはユーザーのデータとして 0644 で書かれるが、「本体にだけ守りがあるのに複製で落ちる」という型ではない。 |
| P-08 境界チェックが Host だけで、Origin を見ていない | 当たらなかった | `localhostGuard` は Host を loopback 名に限定し、状態変更メソッドでは Origin があれば Host との完全一致を要求する。外部 Host・外部 Origin・ malformed Origin・一致 Origin のテストが pristine で PASS。 |
| P-09 手書きパーサーは実パーサーに負ける | 当たらなかった | Origin は `net/url.Parse` を使用している。URL や IP を文字列 split で自前分解する守りは見つからなかった。貼り付け import の行分割は URL パーサーではなく、仕様化された名簿形式の解析。 |
| P-10 特殊用途 IP 範囲の素通り | 対象外 | 外部 URL への接続や SSRF 判定、公開 IP 判定が無い。loopback 許可は固定名のサーバー境界で、IP 範囲列挙による公開アドレス判定ではない。 |
| P-11 ストレージ例外の無言化 | 対象外 | `web/index.html` は localStorage / sessionStorage を使っていない。状態はサーバー側 JSON ファイルにある。 |
| P-12 看板と実態のずれ | 当たらなかった | README の主要な看板（単一バイナリ、オフライン、local server、祝日計算、export）とコードの対応を確認した。FEATURE-MAP の API 数 8、UI id 数 32 を再集計して一致。テスト件数は文書作成時点の記録として書かれていたが、今回テストを増やしたため現行値へ同期した。 |
| P-13 壊れた1行・1値での全滅と無言の化け | **当たった** | PR #14 で Settings の `DaysOff` / `DismissalTimes` には `MaxPeriodDays` の件数上限が入っていたが、同じ検証経路にある世帯ごとの `Household.Spots` と `Household.Unavailable` には件数上限が無かった。上限の根拠となる意味のある最大件数（地点一覧最大 100、曜日 7 種）を超えた入力が pristine で拒否されないことを probe で再現した。 |

## 3. 今回修正した欠陥（1件）

### 欠陥

世帯ごとの `spots` / `unavailable` 配列に件数上限が無く、壊れた・敵対的なデータファイルが読み込み・検証・保存に意味の無い要素をいくらでも踏ませられた。

- `spots` は地点一覧への参照であり、地点一覧自体は `MaxSpots = 100` まで。100 件を超える要素は重複でしかありえず、意味のある選択肢を増やさない。
- `unavailable` の有効値は曜日 0..6 の 7 種だけ。8 件以上は必ず重複を含み、意味のある曜日を増やさない。

### 負の確認（pristine での再現）

修正前に一時 probe `TestLaneProbeValidateRejectsHouseholdCollectionsOverCountLimit` を実行し、次を確認した。

- `spots` に `MaxSpots+1 = 101` 件の有効な地点参照を入れても `ValidateRosterBounds` が拒否しない。
- `unavailable` に有効値 0..6 の繰り返し 8 件を入れても拒否しない。

実測出力は両サブテストで `ValidateRosterBounds must reject a per-household collection over its count limit` となり、FAIL だった。これが修正前の再現証拠である。

### 修正内容

- `internal/plan/plan.go`
  - `MaxUnavailableDays = 7` を追加。
  - `ValidateRosterBounds` で世帯ごとの `Spots` が `MaxSpots` 超、`Unavailable` が `MaxUnavailableDays` 超なら件数と上限を示して拒否。
- `internal/plan/household_collection_caps_test.go`
  - 上限超過を拒否すること（直接 validation と `Store.Load` の両方）。
  - 上限ちょうどを受理すること。
  を追加。
- `FEATURE-MAP.md`
  - 新しい上限 2 行を追加。
  - テスト件数の記録を今回の実測値へ同期。

### 上限値の根拠

PR #14 と同じく「意味のある最大件数」を repo 内の既存体系から取った。

- 世帯ごとの担当地点: 地点一覧の最大件数 `MaxSpots = 100`。
- 世帯ごとの不可曜日: `Unavailable` の有効値が Sunday=0 から Saturday=6 の 7 値であることから 7。

新しい外部仕様や製品約束は追加していない。

## 4. 修正後の実測

| 実測 | 結果 |
|---|---|
| 対象テスト `go test ./internal/plan -run 'Test(Validate\|StoreLoad)(Rejects\|Accepts)HouseholdCollections' -v` | 3 親テスト / 4 サブテストを含め全 PASS |
| `go test ./...` | `ok hataban`、`ok hataban/internal/plan` |
| `go test ./... -json` のテストイベント集計 | run 149 / pass 149 / fail 0 / skip 0 |
| トップレベルテスト数 | 88（root 23 + internal/plan 65） |
| `go vet ./...` | 終了コード 0、出力なし |
| `go build -o .lane-tmp/hataban .` | 成功 |
| `.lane-tmp/hataban version` | `hataban 0.1.0` |
| `git diff --check` | 終了コード 0、出力なし |

テスト件数の前後:

| 状態 | トップレベルテスト | サブテスト込みイベント |
|---|---:|---:|
| pristine `909880c` | 85 | 142 |
| 修正後 | 88 | 149 |

既存テスト総数は減っていない。追加は 3 件で、2 件の表駆動テストにそれぞれ 2 件ずつのサブテストがあるため、イベント数は 7 件増えた。

## 5. 直さなかった項目と根拠

- `Store.Load` の `os.ReadFile` 自体にデータファイル総量の上限は無い。これは観察できたが、repo 内に既存の総量上限体系が無く、上限値を発明することになるため今回は直さなかった。HTTP API 入力には既に 1 MiB の上限がある。
- 貼り付け import で 5 列目以降を読まない挙動は、仕様に「4 列の順」とあるものの、余分な列を拒否すべきという repo 内根拠が無いため欠陥と断定しなかった。
- データファイル/export ファイルの 0644 権限は、複製で権限が落ちる P-07 の型ではなく、製品が 0600 を約束している根拠も見つからなかったため変更しなかった。

## 6. 選ばなかった案

- **修正しない案**: HTTP 入力は 1 MiB で Bounded だから不要とも考えられるが、今回の対象は `Store.Load` が処理する保存データでもあり、PR #14 の修正理由（壊れた・敵対的なデータファイルが検証処理を無制限に歩くこと）と同型だったため選ばなかった。
- **地点数を固定 `MaxSpots` ではなく現在の地点一覧長で制限する案**: 現在の地点数に依存する動的エラーになり、既存の `MaxHouseholds` / `MaxSpots` / `MaxDutyEntries` のような固定上限体系とずれるため選ばなかった。重複要素を除けば `MaxSpots` を超える有効選択はそもそも存在しない。
- **重複を黙って dedupe する案**: 入力を無言で別データへ化けさせる方向であり、P-13 の避けるべき形に近い。既存の方針どおり理由つきで拒否する形を選んだ。
- **ファイル総量上限を先に入れる案**: 有効な最大ファイルサイズを既存定数から厳密に導く必要があり、今回の 1 件に収まらない大きな設計になるため選ばなかった。

## 7. 自己レビュー

- 修正は `ValidateRosterBounds` に入り、HTTP save/import、`Generate`、`Store.Save`、`Store.Load` が既に通る共通経路で効く。
- 既存テストを削除・skip・緩和していない。
- 依存追加、CI 変更、version 変更、README の製品約束変更、tag/release/PR 作成はしていない。
- `FEATURE-MAP.md` の変更は、テスト件数を記録している文書を実測値へ同期するルールに従ったもので、機能説明として新しい上限 2 行だけを追加した。
- 上限ちょうどの入力を受け付けるテストがあるため、境界内の既存利用を不必要に削っていないことを確認した。

## 8. 未検証として残るもの

- 実機ブラウザでの UI 通し操作（サーバー起動、ブラウザ自動起動、印刷画面）。
- Windows / macOS でのファイル配置、ブラウザ起動、rename 挙動。
- Go 1.22 / 1.23 でのビルド（README の要求は Go 1.22 以降だが、今回実測したのは Go 1.24.11）。
- 大規模入力での性能計測。今回実測したのは上限欠落の有無と全テスト合格であり、処理時間の閾値評価ではない。

## 9. ループへの還元

- P-13 の確認手順は「Settings のようなトップレベル collection」だけでなく、`Household.Spots` / `Household.Unavailable` のようなネストした collection も件数上限を確認する必要がある。HataBan は実例として、PR で直した collection の兄弟がネスト側に残る形を示した。
- FEATURE-MAP のような手書き件数は、テスト追加のたびに同じ変更で実測値へ同期しないとすぐ古くなる。今回は同期済み。
