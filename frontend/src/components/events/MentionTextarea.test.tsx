import { useState } from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import '../../i18n/config';
import MentionTextarea from './MentionTextarea';

jest.mock('../../hooks/useMascot', () => ({ useMascotProfile: () => ({ displayName: 'イベマちゃん' }) }));

const onKeyDown = jest.fn();

function Harness({ disabled = false }) {
    const [value, setValue] = useState('');
    return (
        <>
            <MentionTextarea value={value} onValueChange={setValue} candidates={[{ name: 'alice' }, { name: 'bob' }]} onKeyDown={onKeyDown} disabled={disabled} />
            <button onClick={() => setValue('@alice hey')}>prefill</button>
        </>
    );
}

const box = () => screen.getByRole('textbox') as HTMLTextAreaElement;
const type = (value: string) => fireEvent.change(box(), { target: { value } });
const typeAt = (value: string, caret: number) => fireEvent.change(box(), { target: { value, selectionStart: caret, selectionEnd: caret } });
const moveCaret = (caret: number) => {
    box().setSelectionRange(caret, caret);
    fireEvent.select(box());
};
const options = () => screen.queryAllByRole('option').map((o) => o.textContent?.slice(1));
const selected = () => screen.queryByRole('option', { selected: true });

beforeAll(() => {
    global.ResizeObserver = class {
        observe() {}
        unobserve() {}
        disconnect() {}
    };
});

beforeEach(() => onKeyDown.mockClear());

it('completes the highlighted nickname with the keyboard', () => {
    render(<Harness />);
    type('hi @');
    expect(screen.getAllByRole('option')).toHaveLength(3);
    fireEvent.keyDown(box(), { key: 'ArrowDown' });
    expect(selected()).toHaveTextContent('bob');
    fireEvent.keyDown(box(), { key: 'Enter' });
    expect(box()).toHaveValue('hi @bob ');
    expect(box().selectionStart).toBe(8);
    expect(options()).toEqual([]);
    expect(onKeyDown).not.toHaveBeenCalled();
});

it('completes with a click', () => {
    render(<Harness />);
    type('@al');
    fireEvent.click(screen.getByRole('option', { name: /alice/ }));
    expect(box()).toHaveValue('@alice ');
});

it('offers the mascot without taking Enter when nothing matches', () => {
    render(<Harness />);
    type('@zzz');
    expect(screen.getAllByRole('option')).toHaveLength(1);
    expect(selected()).toBeNull();
    fireEvent.keyDown(box(), { key: 'Enter' });
    expect(box()).toHaveValue('@zzz');
    expect(onKeyDown).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('option'));
    expect(box()).toHaveValue('@イベマちゃん ');
});

it('leaves IME composition and Ctrl+Enter alone', () => {
    render(<Harness />);
    type('@al');
    fireEvent.keyDown(box(), { key: 'Enter', keyCode: 229 });
    fireEvent.keyDown(box(), { key: 'Enter', ctrlKey: true });
    expect(box()).toHaveValue('@al');
    expect(onKeyDown).toHaveBeenCalledTimes(2);
});

it('stays closed after Escape until a new mention starts', () => {
    render(<Harness />);
    type('@a');
    fireEvent.keyDown(box(), { key: 'Escape' });
    type('@al');
    expect(options()).toEqual([]);
    type('@');
    expect(options()).not.toEqual([]);
});

it('does not open when the parent replaces the text', () => {
    render(<Harness />);
    type('hey');
    fireEvent.click(screen.getByText('prefill'));
    expect(box()).toHaveValue('@alice hey');
    expect(options()).toEqual([]);
});

it('wraps around with ArrowUp and completes with Tab', () => {
    render(<Harness />);
    type('@');
    fireEvent.keyDown(box(), { key: 'ArrowUp' });
    fireEvent.keyDown(box(), { key: 'Tab' });
    expect(box()).toHaveValue('@イベマちゃん ');
});

it('does not open, or take keys, when the caret only moves into a mention', () => {
    render(<Harness />);
    type('@alice hey');
    moveCaret(3);
    expect(options()).toEqual([]);
    fireEvent.keyDown(box(), { key: 'ArrowDown' });
    fireEvent.keyDown(box(), { key: 'Enter' });
    expect(onKeyDown).toHaveBeenCalledTimes(2);
    expect(box()).toHaveValue('@alice hey');
});

it('closes when the caret leaves the mention, forgetting the moved highlight', () => {
    render(<Harness />);
    type('@');
    fireEvent.keyDown(box(), { key: 'ArrowDown' });
    moveCaret(0);
    expect(options()).toEqual([]);
    type('@zzz');
    expect(selected()).toBeNull();
});

it.each([
    ['the rest of the same nickname', '@alice hey', '@alice hey'],
    ['but not the text that follows', '@alhey', '@alice hey'],
])('replaces %s when completing mid-text', (_name, before, after) => {
    render(<Harness />);
    typeAt(before, 3);
    fireEvent.keyDown(box(), { key: 'Enter' });
    expect(box()).toHaveValue(after);
    expect(box().selectionStart).toBe(7);
});

it('closes while the post is being submitted', () => {
    const { rerender } = render(<Harness />);
    type('@al');
    expect(options()).not.toEqual([]);
    rerender(<Harness disabled />);
    expect(options()).toEqual([]);
});
