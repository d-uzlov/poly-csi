my_id=$1
file=$2
timeout_cs=$3

read uptime _ < /proc/uptime || exit 10
uptime="${uptime%%.*}${uptime#*.}"
uptime=${uptime#"${uptime%%[!0]*}"}
uptime=${uptime:-0}

lock_version=poly_csi_lock_2
read -r header l_id l_start l_end < "$file" || true

if [ "$header" = "" ]; then
echo was empty
elif [ "$header" = "$lock_version" ]; then
	if [ "$l_id" = "" -o "$l_start" = "" -o "$l_end" = "" ]; then
		exit 20
	fi
	if [ ! "$l_id" = "$my_id" ]; then
		if [ "$uptime" -lt "$l_end" ]; then
			exit 21
		fi
	fi
else
	exit 31
fi

l_end=$((uptime + timeout_cs))
echo "$lock_version $my_id $uptime $l_end" > "$file"
