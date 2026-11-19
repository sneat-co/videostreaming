// Package dal4videostreaming builds the keys and records of the approved
// layout:
//
//	ext/videostreaming/platforms/{platform}/channels/{channelID}
//	  …/destinations/{destinationID}
//	  …/backgrounds/{backgroundID}
//	  …/streamEvents/{eventID}
//	ext/videostreaming/platforms/{platform}/handles/{handleLower}
package dal4videostreaming

import (
	"reflect"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	c "github.com/sneat-co/videostreaming/backend/const4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
)

// ChannelRef names one channel.
type ChannelRef struct {
	Platform  string
	ChannelID string
}

// AccountID is the SecretBox binding account of one destination:
// "{platform}/{channelID}/{destinationID}".
func (r ChannelRef) AccountID(destinationID string) string {
	return r.Platform + "/" + r.ChannelID + "/" + destinationID
}

// MediaTargetID is the media link target ID of one background:
// "{platform}/{channelID}/{backgroundID}".
func (r ChannelRef) MediaTargetID(backgroundID string) string {
	return r.Platform + "/" + r.ChannelID + "/" + backgroundID
}

// NewPlatformKey is ext/videostreaming/platforms/{platform}.
func NewPlatformKey(platform string) *record.Key {
	ext := record.NewKeyWithID(c.ExtCollection, c.ExtensionID)
	return record.NewKeyWithParentAndID(ext, c.PlatformsCollection, platform)
}

// NewChannelsRef is the collection of one platform's channels.
func NewChannelsRef(platform string) dal.CollectionRef {
	return dal.NewCollectionRef(c.ChannelsCollection, "", NewPlatformKey(platform))
}

// NewChannelKey is …/platforms/{platform}/channels/{channelID}.
func NewChannelKey(ref ChannelRef) *record.Key {
	return record.NewKeyWithParentAndID(NewPlatformKey(ref.Platform), c.ChannelsCollection, ref.ChannelID)
}

// NewChannelRecord binds a key to a fresh channel DBO.
func NewChannelRecord(ref ChannelRef) (record.Record, *dbo4videostreaming.ChannelDbo) {
	dbo := new(dbo4videostreaming.ChannelDbo)
	return record.NewRecordWithData(NewChannelKey(ref), dbo), dbo
}

// NewHandleKey is …/platforms/{platform}/handles/{handleLower}: handleLower is
// the stored "@"-prefixed handle, lowercased.
func NewHandleKey(platform, handleLower string) *record.Key {
	return record.NewKeyWithParentAndID(NewPlatformKey(platform), c.HandlesCollection, handleLower)
}

// NewHandleRecord binds a key to a fresh handle DBO.
func NewHandleRecord(platform, handleLower string) (record.Record, *dbo4videostreaming.HandleDbo) {
	dbo := new(dbo4videostreaming.HandleDbo)
	return record.NewRecordWithData(NewHandleKey(platform, handleLower), dbo), dbo
}

// NewDestinationKey is …/destinations/{destinationID}.
func NewDestinationKey(ref ChannelRef, destinationID string) *record.Key {
	return record.NewKeyWithParentAndID(NewChannelKey(ref), c.DestinationsCollection, destinationID)
}

// NewDestinationsRef is the collection of a channel's destinations.
func NewDestinationsRef(ref ChannelRef) dal.CollectionRef {
	return dal.NewCollectionRef(c.DestinationsCollection, "", NewChannelKey(ref))
}

// NewDestinationRecord binds a key to a fresh destination DBO.
func NewDestinationRecord(ref ChannelRef, id string) (record.Record, *dbo4videostreaming.DestinationDbo) {
	dbo := new(dbo4videostreaming.DestinationDbo)
	return record.NewRecordWithData(NewDestinationKey(ref, id), dbo), dbo
}

// NewBackgroundKey is …/backgrounds/{backgroundID}.
func NewBackgroundKey(ref ChannelRef, backgroundID string) *record.Key {
	return record.NewKeyWithParentAndID(NewChannelKey(ref), c.BackgroundsCollection, backgroundID)
}

// NewBackgroundsRef is the collection of a channel's backgrounds.
func NewBackgroundsRef(ref ChannelRef) dal.CollectionRef {
	return dal.NewCollectionRef(c.BackgroundsCollection, "", NewChannelKey(ref))
}

// NewBackgroundRecord binds a key to a fresh background DBO.
func NewBackgroundRecord(ref ChannelRef, id string) (record.Record, *dbo4videostreaming.BackgroundDbo) {
	dbo := new(dbo4videostreaming.BackgroundDbo)
	return record.NewRecordWithData(NewBackgroundKey(ref, id), dbo), dbo
}

// NewEventKey is …/streamEvents/{eventID}.
func NewEventKey(ref ChannelRef, eventID string) *record.Key {
	return record.NewKeyWithParentAndID(NewChannelKey(ref), c.EventsCollection, eventID)
}

// NewEventsRef is the collection of a channel's audit rows.
func NewEventsRef(ref ChannelRef) dal.CollectionRef {
	return dal.NewCollectionRef(c.EventsCollection, "", NewChannelKey(ref))
}

// SelectChildren queries every record of a child collection into fresh DBOs.
func SelectChildren[T any](col dal.CollectionRef) dal.Query {
	return dal.NewQueryBuilder(dal.From(col)).SelectIntoRecord(func() record.Record {
		return record.NewRecordWithIncompleteKey(col.Name(), reflect.String, new(T))
	})
}

// SelectKeys queries only the keys of a collection.
func SelectKeys(col dal.CollectionRef) dal.Query {
	return dal.NewQueryBuilder(dal.From(col)).SelectKeysOnly(reflect.String)
}

// SelectChannelsWhereContains queries the channels whose array field holds value.
func SelectChannelsWhereContains(platform, field, value string) dal.Query {
	return dal.NewQueryBuilder(dal.From(NewChannelsRef(platform))).WhereArrayContains(field, value).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(c.ChannelsCollection, reflect.String, new(dbo4videostreaming.ChannelDbo))
		})
}
