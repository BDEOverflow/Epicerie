import { useEffect, useState, type FormEvent } from 'react'
import { Button } from '../Button'
import { adminDeliveryPeople, type DeliveryPerson } from './adminApi'

type Props = {
  token: string
  disabled: boolean
  run: <T>(request: Promise<T>, apply: (result: T) => void) => Promise<boolean>
}

export function DeliveryPeoplePage({ token, disabled, run }: Props) {
  const [people, setPeople] = useState<DeliveryPerson[]>([])
  const [name, setName] = useState('')
  const [discordId, setDiscordId] = useState('')

  useEffect(() => {
    run(adminDeliveryPeople(token), setPeople)
  }, [token, run])

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (await run(adminDeliveryPeople(token, { name, discord_id: discordId }), setPeople)) {
      setName('')
      setDiscordId('')
    }
  }

  return (
    <>
      <form className="admin-person type-small" onSubmit={submit}>
        <input
          aria-label="Nom du livreur"
          maxLength={40}
          minLength={2}
          onChange={(event) => setName(event.target.value)}
          placeholder="Nom"
          required
          value={name}
        />
        <input
          aria-label="ID utilisateur Discord"
          inputMode="numeric"
          onChange={(event) => setDiscordId(event.target.value.trim())}
          pattern="[0-9]{17,20}"
          placeholder="ID Discord (17 à 20 chiffres)"
          required
          value={discordId}
        />
        <Button disabled={disabled} size="sm" type="submit">Ajouter</Button>
      </form>
      <ul className="admin-list">
        {people.map((person) => (
          <li className="admin-row admin-shop" key={person.name}>
            <strong className="type-body">{person.name}</strong>
            <span className="type-small">{person.discord_id || 'sans ID'}</span>
          </li>
        ))}
      </ul>
    </>
  )
}
