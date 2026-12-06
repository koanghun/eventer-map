// Japanese prefecture names by JIS X 0401 code (index + 1), matching the backend's recap regions.
const PREFECTURES: { ja: string; en: string; ko: string }[] = [
    { ja: '北海道', en: 'Hokkaido', ko: '홋카이도' }, { ja: '青森県', en: 'Aomori', ko: '아오모리현' },
    { ja: '岩手県', en: 'Iwate', ko: '이와테현' }, { ja: '宮城県', en: 'Miyagi', ko: '미야기현' },
    { ja: '秋田県', en: 'Akita', ko: '아키타현' }, { ja: '山形県', en: 'Yamagata', ko: '야마가타현' },
    { ja: '福島県', en: 'Fukushima', ko: '후쿠시마현' }, { ja: '茨城県', en: 'Ibaraki', ko: '이바라키현' },
    { ja: '栃木県', en: 'Tochigi', ko: '도치기현' }, { ja: '群馬県', en: 'Gunma', ko: '군마현' },
    { ja: '埼玉県', en: 'Saitama', ko: '사이타마현' }, { ja: '千葉県', en: 'Chiba', ko: '지바현' },
    { ja: '東京都', en: 'Tokyo', ko: '도쿄도' }, { ja: '神奈川県', en: 'Kanagawa', ko: '가나가와현' },
    { ja: '新潟県', en: 'Niigata', ko: '니가타현' }, { ja: '富山県', en: 'Toyama', ko: '도야마현' },
    { ja: '石川県', en: 'Ishikawa', ko: '이시카와현' }, { ja: '福井県', en: 'Fukui', ko: '후쿠이현' },
    { ja: '山梨県', en: 'Yamanashi', ko: '야마나시현' }, { ja: '長野県', en: 'Nagano', ko: '나가노현' },
    { ja: '岐阜県', en: 'Gifu', ko: '기후현' }, { ja: '静岡県', en: 'Shizuoka', ko: '시즈오카현' },
    { ja: '愛知県', en: 'Aichi', ko: '아이치현' }, { ja: '三重県', en: 'Mie', ko: '미에현' },
    { ja: '滋賀県', en: 'Shiga', ko: '시가현' }, { ja: '京都府', en: 'Kyoto', ko: '교토부' },
    { ja: '大阪府', en: 'Osaka', ko: '오사카부' }, { ja: '兵庫県', en: 'Hyogo', ko: '효고현' },
    { ja: '奈良県', en: 'Nara', ko: '나라현' }, { ja: '和歌山県', en: 'Wakayama', ko: '와카야마현' },
    { ja: '鳥取県', en: 'Tottori', ko: '돗토리현' }, { ja: '島根県', en: 'Shimane', ko: '시마네현' },
    { ja: '岡山県', en: 'Okayama', ko: '오카야마현' }, { ja: '広島県', en: 'Hiroshima', ko: '히로시마현' },
    { ja: '山口県', en: 'Yamaguchi', ko: '야마구치현' }, { ja: '徳島県', en: 'Tokushima', ko: '도쿠시마현' },
    { ja: '香川県', en: 'Kagawa', ko: '가가와현' }, { ja: '愛媛県', en: 'Ehime', ko: '에히메현' },
    { ja: '高知県', en: 'Kochi', ko: '고치현' }, { ja: '福岡県', en: 'Fukuoka', ko: '후쿠오카현' },
    { ja: '佐賀県', en: 'Saga', ko: '사가현' }, { ja: '長崎県', en: 'Nagasaki', ko: '나가사키현' },
    { ja: '熊本県', en: 'Kumamoto', ko: '구마모토현' }, { ja: '大分県', en: 'Oita', ko: '오이타현' },
    { ja: '宮崎県', en: 'Miyazaki', ko: '미야자키현' }, { ja: '鹿児島県', en: 'Kagoshima', ko: '가고시마현' },
    { ja: '沖縄県', en: 'Okinawa', ko: '오키나와현' },
];

/** Localized prefecture name; Chinese uses the Japanese kanji name. */
export function prefectureName(code: number, lang: string): string {
    const p = PREFECTURES[code - 1];
    if (!p) return String(code);
    if (lang.startsWith('en')) return p.en;
    if (lang.startsWith('ko')) return p.ko;
    return p.ja;
}
