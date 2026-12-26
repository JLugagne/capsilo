import { useState } from 'react';
import { SmilePlus } from 'lucide-react';
import { api, Reaction, REACTIONS } from '../api';

interface ReactionsBarProps {
  artefactId: string;
  commentId: string;
  reactions: Reaction[];
  onChanged: (reactions: Reaction[]) => void;
  notify: (msg: string, kind?: 'ok' | 'error') => void;
}

export function ReactionsBar({ artefactId, commentId, reactions, onChanged, notify }: ReactionsBarProps) {
  const [picking, setPicking] = useState(false);
  const [busy, setBusy] = useState(false);

  const toggle = async (emoji: string) => {
    if (busy) return;
    const mine = reactions.some((r) => r.emoji === emoji && r.mine);
    setBusy(true);
    setPicking(false);
    try {
      const res = await api.setReaction(artefactId, commentId, emoji, !mine);
      onChanged(res.reactions);
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="reactions" data-testid="reactions" onClick={(e) => e.stopPropagation()}>
      {reactions.map((r) => (
        <button
          key={r.emoji}
          type="button"
          className={`reaction-chip ${r.mine ? 'is-mine' : ''}`}
          aria-pressed={r.mine}
          title={r.mine ? 'Remove your reaction' : 'React'}
          onClick={() => void toggle(r.emoji)}
        >
          <span>{r.emoji}</span>
          <span className="tabular">{r.count}</span>
        </button>
      ))}
      <div className="reaction-add">
        <button type="button" className="studio-c-iconbtn" aria-label="Add reaction" title="Add reaction" onClick={() => setPicking((p) => !p)}>
          <SmilePlus size={13} />
        </button>
        {picking && (
          <div className="reaction-picker" role="menu">
            {REACTIONS.map((e) => (
              <button key={e} type="button" role="menuitem" aria-label={`React ${e}`} onClick={() => void toggle(e)}>
                {e}
              </button>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
