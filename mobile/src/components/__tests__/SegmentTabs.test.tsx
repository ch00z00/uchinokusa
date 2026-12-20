import { fireEvent, render, screen } from '@testing-library/react-native';

import '@/i18n';
import { SegmentTabs } from '../SegmentTabs';

const tabs = [
  { key: 'tasks', label: 'タスク', count: 4 },
  { key: 'suggestions', label: '提案', count: 0 },
] as const;

describe('SegmentTabs（画面の中の切り替え。件数のチップつき）', () => {
  it('タブの名前と、1件以上の件数をチップで出す（0件はチップを出さない）', async () => {
    await render(<SegmentTabs tabs={tabs} selected="tasks" onChange={jest.fn()} />);
    expect(screen.getByText('タスク')).toBeOnTheScreen();
    expect(screen.getByText('4')).toBeOnTheScreen();
    expect(screen.queryByText('0')).toBeNull();
  });

  it('読み上げでは、タブとして名前・件数・選ばれているかを伝える', async () => {
    await render(<SegmentTabs tabs={tabs} selected="tasks" onChange={jest.fn()} />);
    const task = screen.getByRole('tab', { name: 'タスク、4件' });
    expect(task.props.accessibilityState).toMatchObject({ selected: true });
    expect(screen.getByRole('tab', { name: '提案、0件' }).props.accessibilityState).toMatchObject({
      selected: false,
    });
  });

  it('押したタブを知らせる', async () => {
    const onChange = jest.fn();
    await render(<SegmentTabs tabs={tabs} selected="tasks" onChange={onChange} />);
    await fireEvent.press(screen.getByText('提案'));
    expect(onChange).toHaveBeenCalledWith('suggestions');
  });
});
