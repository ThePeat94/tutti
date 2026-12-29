import { IconPlus } from '@tabler/icons-react';
import { maxPeople } from '../api.ts';
import { Avatar } from '../ui/Avatar.tsx';
import { awayTitles, isListening, statusText } from './format.ts';
import styles from './Listeners.module.css';
import { useCurrentRoom } from './RoomContext.ts';
import { useInvite } from './useInvite.ts';

const headline = (listening: number, all: number) => {
  if (all === 1) return 'Only you so far';
  return listening > 0 && listening < all ? `${listening} of ${all} listening` : `${all} people`;
};

export function Listeners() {
  const { room, people, myself } = useCurrentRoom();
  const invite = useInvite(room.code);
  return (
    <section aria-labelledby="listeners">
      <h2 id="listeners" className={styles.headline}>
        {headline(people.filter(isListening).length, people.length)}
      </h2>
      <ul className={styles.people}>
        {people.map((person) => (
          <li key={person.id}>
            <Avatar person={person} ink={person.ink} size={48} away={person.status in awayTitles} />
            <span className={styles.name}>{person === myself ? 'You' : person.name}</span>
            <span className={styles.status}>{statusText(person)}</span>
          </li>
        ))}
        {people.length < maxPeople && (
          <li>
            <button type="button" className={styles.invite} onClick={invite}>
              <span>
                <IconPlus size={22} aria-hidden="true" />
              </span>
              Invite
            </button>
          </li>
        )}
      </ul>
    </section>
  );
}
