# iOS v1.8.0 リリースノート

技術的な変更の一覧は [CHANGELOG](../../CHANGELOG.md) を参照。

---

## App Store「このバージョンの新機能」（ユーザー向け・提出用）

```
ずんだもんとのおしゃべりを、もっと良くしていくためのアップデートなのだ！

・アップデートのお知らせ画面から、App Storeを開けるようになりました
・アプリの改善のため、通話や電話予約などの利用状況の計測を追加しました
・アプリで使っているライブラリを新しくしました

これからもずんだもんをよろしくなのだ！
```

---

## App Store「説明」の末尾に追加（提出用）

小口電子データライセンスの決まりで、登録番号の表示が必要。

```
VOICEVOX:ずんだもん
ずんずんPJ番号：1114
```

---

## GitHub Release 本文（タグ `ios/v1.8.0` を打った後に使用）

```markdown
## iOS v1.8.0

### Added
- 通話・電話予約・エージェントの利用状況を Firebase Analytics で計測（#123）

### Changed
- チャットとエージェントの AI モデルを gpt-6-luna に変更
- Firebase を 13.3.0、Google Mobile Ads を 13.13.0 に更新（#125）
- SKAdNetwork ID を9件追加（#125）

### Fixed
- 強制アップデート画面のボタンから App Store を開けるように修正（#120）

**Full Changelog**: https://github.com/takoikatakotako/ZunTalk/compare/ios/v1.7.0...ios/v1.8.0
```

---

## 提出前チェックリスト

- [ ] #125（ライブラリ更新）が `main` にマージ済み
- [ ] `ZunTalk-Production` スキーム・バージョン 1.8.0 でアーカイブ・アップロード
- [ ] アップロード成功後にタグ `ios/v1.8.0` を打つ → GitHub Release 作成
- [ ] TestFlight で動作確認
  - [ ] 通話、電話予約、着信（出る・拒否する）、エージェント会話
  - [ ] 連絡先画面の下部にテスト広告が表示される
  - [ ] Firebase Analytics にイベントが届く
  - [ ] Firebase Crashlytics にクラッシュレポートが届く
- [ ] App Store の説明文に「ずんずんPJ番号：1114」を追加
- [ ] 審査提出
