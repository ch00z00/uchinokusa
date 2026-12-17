import { render, screen } from '@testing-library/react-native';

import { ListRow } from '@/components/ListRow';

jest.mock('expo-symbols', () => ({ SymbolView: () => null }));

describe('ListRow の note（行の下に、幅いっぱいで添える補足）', () => {
  it('note を渡すと、右の値（detail）を題名と同じ1行目に置き、その下に note を出す', async () => {
    await render(<ListRow title="地域" detail="東京都 世田谷区" note="この地域の天気にあわせて提案します" />);
    const titleLine = screen.getByTestId('list-row-title-line');
    // 右の値が、題名の行の中にある（note が右の値に押されて折り返さない）
    expect(screen.getByText('東京都 世田谷区')).toBeOnTheScreen();
    expect(titleLine).toContainElement(screen.getByText('東京都 世田谷区'));
    expect(titleLine).not.toContainElement(screen.getByText('この地域の天気にあわせて提案します'));
  });

  it('note がなければ、これまでどおり右の値は題名の行の外（右端）に置く', async () => {
    await render(<ListRow title="作成日" detail="2026年12月9日(水)" />);
    expect(screen.getByTestId('list-row-title-line')).not.toContainElement(screen.getByText('2026年12月9日(水)'));
  });
});
