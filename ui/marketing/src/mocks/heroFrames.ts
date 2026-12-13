export type HeroFrame = 'empty' | 'typed' | 'card' | 'final';
export type ChannelId = 'whatsapp' | 'app' | 'try';

export interface HeroState {
  typing: boolean;
  typed: boolean;
  sendPressing: boolean;
  loading: boolean;
  cardShown: boolean;
  rowsShown: boolean;
  publishPressing: boolean;
  published: boolean;
  tab: ChannelId;
  askShown: boolean;
  approvedShown: boolean;
  answerShown: boolean;
  clearing: boolean;
}

const empty: HeroState = {
  typing: false,
  typed: false,
  sendPressing: false,
  loading: false,
  cardShown: false,
  rowsShown: false,
  publishPressing: false,
  published: false,
  tab: 'whatsapp',
  askShown: false,
  approvedShown: false,
  answerShown: false,
  clearing: false,
};

const typed: HeroState = { ...empty, typed: true };
const card: HeroState = { ...typed, cardShown: true, rowsShown: true };

export const heroFrames: Record<HeroFrame, HeroState> = {
  empty,
  typed,
  card,
  final: { ...card, published: true, askShown: true, approvedShown: true, answerShown: true },
};
